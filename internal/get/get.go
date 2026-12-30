// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package get

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
	"github.com/nicholas-fedor/git-credential-oauth/internal/oauth"
)

// Deps are the collaborators for a credential get.
//
// Deps has no git runner. A credential request cannot mutate git config.
type Deps struct {
	// Config reads oauth git config keys. Nil means every key is unset.
	Config ConfigReader

	// Auth acquires the OAuth token.
	Auth oauth.Acquirer

	// Forges looks up and derives OAuth clients.
	Forges forge.Registry

	// Log receives diagnostic events. Nil is a no-op.
	Log Logger

	// Now supplies the current instant. Nil uses [time.Now].
	Now func() time.Time
}

// Service obtains an OAuth credential for a git request.
type Service struct {
	// Deps are the collaborators for Get.
	Deps Deps
}

// setting binds one git config key to the field that holds its value.
type setting struct {
	// value is the field. It is empty when the key is unset.
	value *string

	// key is the full git config key.
	key string
}

// DefaultExpiryMargin is subtracted from token expiry before git sees it.
const DefaultExpiryMargin = 2 * time.Minute

// Get returns an ordered credential response for req.
//
// A remote that is not https is refused before the Git config is read.
// Warnings about the config are logged even when the request fails.
//
// Parameters:
//   - ctx: cancellation and deadline for config lookup and token acquisition.
//   - req: git credential request.
//   - opts: bearer and device-flow options.
//
// Returns:
//   - credential.Response: ordered credential attributes.
//   - error: a refused remote, an endpoint key with no host scope, missing
//     configuration, config lookup failure, or token acquisition failure.
func (s Service) Get(
	ctx context.Context,
	req credential.Request,
	opts Options,
) (credential.Response, error) {
	gitURL, err := remoteURL(req)
	if err != nil {
		return credential.Response{}, err
	}

	overrides, err := s.readOverrides(ctx, gitURL)
	if err != nil {
		return credential.Response{}, err
	}

	overrides, err = s.enforceScope(ctx, gitURL, overrides, opts)
	if err != nil {
		return credential.Response{}, err
	}

	resolved, err := resolve(ctx, s.Deps.Forges, gitURL, req, opts, overrides)
	s.noteWarnings(ctx, &resolved)

	if err != nil {
		return credential.Response{}, err
	}

	token, err := s.acquire(ctx, &resolved)
	if err != nil {
		return credential.Response{}, err
	}

	return emit(req, resolved.Detected, token, opts, s.now(), resolved.Margin), nil
}

// acquire obtains a token for the resolved client.
//
// Parameters:
//   - ctx: cancellation and deadline for the grant.
//   - resolved: client, redirect, and grant input.
//
// Returns:
//   - oauth.Token: acquired token.
//   - error: nil-acquirer, missing client secret, or token acquisition failure.
func (s Service) acquire(
	ctx context.Context,
	resolved *resolution,
) (oauth.Token, error) {
	if s.Deps.Auth == nil {
		return oauth.Token{}, errNilAcquirer
	}

	token, err := s.Deps.Auth.Acquire(ctx, resolved.Config, resolved.Input)
	if err != nil {
		return oauth.Token{}, wrapAcquire(err, resolved)
	}

	return token, nil
}

// enforceScope limits what a key without a host scope can do.
//
// Such a key applies to every remote, also to a hostile one. The scope of a key
// is read only when it matters.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - gitURL: Git remote URL matched by git config.
//   - overrides: git config values already read for the URL.
//   - opts: selects the authorization or the device endpoint.
//
// Returns:
//   - configOverrides: values the request may use, and the keys that were
//     dropped.
//   - error: errUnscopedEndpoint naming each refused key, or a config lookup
//     failure.
func (s Service) enforceScope(
	ctx context.Context,
	gitURL string,
	overrides configOverrides,
	opts Options,
) (configOverrides, error) {
	remote := namedHost(gitURL)
	endpoints := foreignEndpoints(remote, &overrides, opts)
	client := s.exposedClient(remote, &overrides)

	keys := settingKeys(slices.Concat(endpoints, client))
	if len(keys) == 0 {
		return overrides, nil
	}

	scoped, err := s.Deps.Config.GetScoped(ctx, gitURL, keys)
	if err != nil {
		return configOverrides{}, fmt.Errorf("read scope of %s: %w", joinKeys(keys), err)
	}

	err = refuseUnscoped(remote, endpoints, scoped)
	if err != nil {
		return configOverrides{}, err
	}

	for _, entry := range client {
		*entry.value = scoped[entry.key]

		if *entry.value == "" {
			overrides.Ignored = append(overrides.Ignored, entry.key)
		}
	}

	warnIgnoredKeys(ctx, s.Deps.Log, overrides.Ignored)

	return overrides, nil
}

// exposedClient returns the client ID and secret that need a host scope, unless
// the remote is in the registry.
//
// A hostile remote can send the browser on to the forge that knows the client
// ID. The helper would then give the resulting code and the secret to the
// hostile token endpoint, which can exchange them for a token on that forge. A
// remote cannot change the endpoints of a host in the registry.
//
// Parameters:
//   - remote: host of the Git remote.
//   - overrides: git config values already read for the remote.
//
// Returns:
//   - []setting: the client settings that have a value.
func (s Service) exposedClient(remote string, overrides *configOverrides) []setting {
	if s.Deps.Forges == nil {
		return nil
	}

	_, registered := s.Deps.Forges.Lookup(remote)
	if registered {
		return nil
	}

	client := []setting{
		{key: credential.ConfigClientID, value: &overrides.ClientID},
		{key: credential.ConfigClientSecret, value: &overrides.ClientSecret},
	}

	return slices.DeleteFunc(client, func(entry setting) bool {
		return *entry.value == ""
	})
}

// noteWarnings logs non-fatal resolve findings.
//
// An invalid expiry margin and GitLab-shaped scopes on Gitea or Forgejo are
// warnings. Published metadata that was not used is a debug event, because the
// usual endpoints often work without it. None of them fails the request.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - resolved: resolved client and warning flags.
func (s Service) noteWarnings(ctx context.Context, resolved *resolution) {
	if resolved.MarginInvalid {
		warnInvalidMargin(ctx, s.Deps.Log, resolved.MarginRaw)
	}

	noteScopeShape(ctx, s.Deps.Log, resolved.Detected.Kind, resolved.Scopes)
	noteIgnoredMetadata(ctx, s.Deps.Log, resolved.Detected.Host, resolved.MetadataErr)
}

// now returns Deps.Now or [time.Now] when Now is nil.
//
// Parameters:
//   - s: service whose clock is read.
//
// Returns:
//   - [time.Time]: injected clock, or the current time.
func (s Service) now() time.Time {
	if s.Deps.Now == nil {
		return time.Now()
	}

	return s.Deps.Now()
}

// readOverrides loads every oauth git config key for gitURL.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - gitURL: Git remote URL matched by git config.
//
// Returns:
//   - configOverrides: values that were set.
//   - error: config lookup failure.
func (s Service) readOverrides(
	ctx context.Context,
	gitURL string,
) (configOverrides, error) {
	var overrides configOverrides

	if s.Deps.Config == nil {
		return overrides, nil
	}

	settings := []setting{
		{key: credential.ConfigClientID, value: &overrides.ClientID},
		{key: credential.ConfigClientSecret, value: &overrides.ClientSecret},
		{key: credential.ConfigScopes, value: &overrides.Scopes},
		{key: credential.ConfigAuthURL, value: &overrides.AuthURL},
		{key: credential.ConfigTokenURL, value: &overrides.TokenURL},
		{key: credential.ConfigDeviceAuthURL, value: &overrides.DeviceAuthURL},
		{key: credential.ConfigRedirectURL, value: &overrides.RedirectURL},
		{key: credential.ConfigExpiryMargin, value: &overrides.ExpiryMargin},
	}

	values, err := s.Deps.Config.Get(ctx, gitURL, settingKeys(settings))
	if err != nil {
		return configOverrides{}, fmt.Errorf("read git config: %w", err)
	}

	for _, entry := range settings {
		*entry.value = values[entry.key]
	}

	return overrides, nil
}

// settingKeys returns the key of each setting, in order.
//
// Parameters:
//   - settings: settings to name.
//
// Returns:
//   - []string: full git config keys.
func settingKeys(settings []setting) []string {
	keys := make([]string, 0, len(settings))

	for _, entry := range settings {
		keys = append(keys, entry.key)
	}

	return keys
}

// foreignEndpoints returns the endpoint keys that name a server other than the
// remote.
//
// Only the keys the grant uses are returned. They matter for a refresh too,
// because a failed refresh starts the grant. A path names no server, so it is
// never foreign.
//
// Parameters:
//   - remote: host of the Git remote.
//   - overrides: git config values already read for the remote.
//   - opts: selects the authorization or the device endpoint.
//
// Returns:
//   - []setting: endpoint settings that need a host scope.
func foreignEndpoints(remote string, overrides *configOverrides, opts Options) []setting {
	grant := setting{key: credential.ConfigAuthURL, value: &overrides.AuthURL}
	if opts.Device {
		grant = setting{key: credential.ConfigDeviceAuthURL, value: &overrides.DeviceAuthURL}
	}

	endpoints := []setting{
		grant,
		{key: credential.ConfigTokenURL, value: &overrides.TokenURL},
	}

	return slices.DeleteFunc(endpoints, func(entry setting) bool {
		named := namedHost(*entry.value)

		return named == "" || httpsurl.SameHost(named, remote)
	})
}

// refuseUnscoped returns an error for the endpoint keys without a host scope.
//
// Git sends the token to the remote. A hostile remote could receive a token that
// the user approved for the server that the key names.
//
// Parameters:
//   - remote: host of the Git remote.
//   - endpoints: endpoint settings that need a host scope.
//   - scoped: values that were set for the remote, by key.
//
// Returns:
//   - error: errUnscopedEndpoint naming each refused key, or nil.
func refuseUnscoped(remote string, endpoints []setting, scoped map[string]string) error {
	// The config can change between the two lookups, so a scoped key counts only
	// when it holds the value in use.
	unscoped := slices.DeleteFunc(slices.Clone(endpoints), func(entry setting) bool {
		return scoped[entry.key] == *entry.value
	})

	if len(unscoped) == 0 {
		return nil
	}

	return fmt.Errorf(
		"%w, so %q cannot use the server it names: %s. Scope each key to the Git host "+
			"that uses that server, as in %s",
		errUnscopedEndpoint, remote, joinKeys(settingKeys(unscoped)),
		credential.ScopedConfigKey(credential.ConfigTokenURL, "https://<git host>"),
	)
}

// warnIgnoredKeys logs client keys that were left out for having no host scope.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - log: destination. Nil skips the warning.
//   - keys: full git config keys. Empty skips the warning.
func warnIgnoredKeys(ctx context.Context, log Logger, keys []string) {
	if log == nil || len(keys) == 0 {
		return
	}

	log.Warn(ctx, "ignored oauth client keys with no host scope", "keys", keys)
}

// warnInvalidMargin logs a duration that could not be parsed.
//
// A nil logger is ignored.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - log: destination. Nil skips the warning.
//   - raw: duration text that failed to parse.
func warnInvalidMargin(ctx context.Context, log Logger, raw string) {
	if log == nil {
		return
	}

	log.Warn(ctx, "invalid oauth expiry margin", "value", raw)
}

// noteScopeShape warns when a Gitea or Forgejo host uses a GitLab-shaped scope.
//
// The request is not failed.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - log: destination. Nil skips the warning.
//   - kind: forge family. Only Gitea and Forgejo warn.
//   - scopes: configured scope names.
func noteScopeShape(
	ctx context.Context,
	log Logger,
	kind forge.Kind,
	scopes []string,
) {
	matched := offendingScopes(kind, scopes)
	if log == nil || len(matched) == 0 {
		return
	}

	log.Warn(ctx, "gitlab-shaped scope on gitea or forgejo", "scopes", matched)
}

// noteIgnoredMetadata logs why a server's published metadata was not used.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - log: destination. Nil skips the event.
//   - host: Git hostname.
//   - reason: why the metadata was not used. Nil skips the event.
func noteIgnoredMetadata(ctx context.Context, log Logger, host string, reason error) {
	if log == nil || reason == nil {
		return
	}

	log.Debug(ctx, "ignored published oauth metadata", "host", host, "reason", reason)
}

// wrapAcquire wraps a token acquisition error and preserves
// ErrDeviceUnsupported.
//
// A missing client secret is reported as missing configuration, because the user
// can fix it by setting a key.
//
// A forge that rejects the client cannot say that a configured key was left out,
// so the message names each ignored key. It also says how to fix a refusal that
// the user can resolve on the forge.
//
// Parameters:
//   - err: error from Acquire.
//   - resolved: remote, client, and the keys dropped for having no host scope.
//
// Returns:
//   - error: *MissingConfigError when the client secret is missing, otherwise a
//     wrapped acquisition error. ErrDeviceUnsupported still matches.
func wrapAcquire(err error, resolved *resolution) error {
	if errors.Is(err, oauth.ErrMissingSecret) {
		return resolved.missingConfig(forge.SecretHint(resolved.GitURL))
	}

	if errors.Is(err, oauth.ErrDeviceUnsupported) {
		return fmt.Errorf("device flow unsupported: %w", err)
	}

	hint := refusalHint(err, resolved.Client) + ignoredHint(resolved.Ignored)
	if hint != "" {
		return fmt.Errorf("acquire oauth token: %w.%s", err, hint)
	}

	return fmt.Errorf("acquire oauth token: %w", err)
}
