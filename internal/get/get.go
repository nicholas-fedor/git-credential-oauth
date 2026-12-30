// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package get

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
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

// overrideSetter binds one git config key to the field it fills.
type overrideSetter struct {
	// apply records the trimmed value and marks the field as found.
	apply func(string)

	// key is the full git config key to read.
	key string
}

// DefaultExpiryMargin is subtracted from token expiry before git sees it.
const DefaultExpiryMargin = 2 * time.Minute

const (
	// keyClientID is the full git config key for the OAuth client ID.
	keyClientID = "credential.oauthClientId"

	// keyClientSecret is the full git config key for the OAuth client secret.
	keyClientSecret = "credential.oauthClientSecret"

	// keyScopes is the full git config key for OAuth scopes.
	keyScopes = "credential.oauthScopes"

	// keyAuthURL is the full git config key for the authorization URL.
	keyAuthURL = "credential.oauthAuthURL"

	// keyTokenURL is the full git config key for the token URL.
	keyTokenURL = "credential.oauthTokenURL"

	// keyDeviceAuthURL is the full git config key for the device authorization
	// URL.
	keyDeviceAuthURL = "credential.oauthDeviceAuthURL"

	// keyRedirectURL is the full git config key for the redirect URL.
	keyRedirectURL = "credential.oauthRedirectURL"

	// keyExpiryMargin is the full git config key for the expiry safety margin.
	keyExpiryMargin = "credential.oauthExpiryMargin"
)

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

	err = s.checkEndpointScope(ctx, gitURL, overrides, opts)
	if err != nil {
		return credential.Response{}, err
	}

	overrides, err = s.ignoreUnscopedClient(ctx, gitURL, overrides)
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

// checkEndpointScope refuses an unscoped endpoint key that names a server other
// than the remote.
//
// Git sends the token to the remote. An unscoped key applies to every remote, so
// a hostile one could receive a token that the user approved for the named
// server.
//
// Only the keys the grant uses are checked. They are checked for a refresh too,
// because a failed refresh starts the grant. A path names no server, so it is
// always accepted.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - gitURL: Git remote URL matched by git config.
//   - overrides: git config values already read for the URL.
//   - opts: selects the authorization or the device endpoint.
//
// Returns:
//   - error: errUnscopedEndpoint naming each refused key, or a config lookup
//     failure.
func (s Service) checkEndpointScope(
	ctx context.Context,
	gitURL string,
	overrides configOverrides,
	opts Options,
) error {
	grantKey, grantURL := keyAuthURL, overrides.AuthURL
	if opts.Device {
		grantKey, grantURL = keyDeviceAuthURL, overrides.DeviceAuthURL
	}

	endpoints := []struct{ key, ref string }{
		{key: grantKey, ref: grantURL},
		{key: keyTokenURL, ref: overrides.TokenURL},
	}

	remote := namedHost(gitURL)

	var unscoped []string

	for _, endpoint := range endpoints {
		named := namedHost(endpoint.ref)
		if named == "" || forge.SameHost(named, remote) {
			continue
		}

		scoped, _, err := s.readScopedKey(ctx, endpoint.key, gitURL)
		if err != nil {
			return err
		}

		// The config can change between the two lookups, so a scoped key counts
		// only when it holds the value in use.
		if scoped != endpoint.ref {
			unscoped = append(unscoped, endpoint.key)
		}
	}

	if len(unscoped) == 0 {
		return nil
	}

	return fmt.Errorf(
		"%w, so %q cannot use the server it names: %s. Scope each key to the Git host "+
			"that uses that server, as in credential.https://<git host>.oauthTokenURL",
		errUnscopedEndpoint, remote, joinKeys(unscoped),
	)
}

// ignoreUnscopedClient drops a client ID and secret that apply to every remote,
// unless the remote is in the registry. A warning names each dropped key.
//
// A hostile remote can send the browser on to the forge that knows the client
// ID. The helper would then give the resulting code and the secret to the
// hostile token endpoint, which can exchange them for a token on that forge. A
// remote cannot change the endpoints of a host in the registry.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - gitURL: Git remote URL matched by git config.
//   - overrides: git config values already read for the URL.
//
// Returns:
//   - configOverrides: values with only a scoped client ID and secret, and the
//     keys that were dropped.
//   - error: config lookup failure.
func (s Service) ignoreUnscopedClient(
	ctx context.Context,
	gitURL string,
	overrides configOverrides,
) (configOverrides, error) {
	if s.Deps.Forges == nil {
		return overrides, nil
	}

	_, registered := s.Deps.Forges.Lookup(namedHost(gitURL))
	if registered {
		return overrides, nil
	}

	client := []struct {
		value *string
		found *bool
		key   string
	}{
		{key: keyClientID, value: &overrides.ClientID, found: &overrides.ClientIDFound},
		{key: keyClientSecret, value: &overrides.ClientSecret, found: &overrides.ClientSecretFound},
	}

	for _, setting := range client {
		if !*setting.found {
			continue
		}

		scoped, found, err := s.readScopedKey(ctx, setting.key, gitURL)
		if err != nil {
			return configOverrides{}, err
		}

		*setting.value, *setting.found = scoped, found

		if !found {
			overrides.Ignored = append(overrides.Ignored, setting.key)
		}
	}

	warnIgnoredKeys(ctx, s.Deps.Log, overrides.Ignored)

	return overrides, nil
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

// readInto applies key when it is set.
//
// A config lookup error is returned. An unset key does not call apply.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - gitURL: Git remote URL matched by git config.
//   - key: full git config key.
//   - apply: called with the trimmed value when the key is set.
//
// Returns:
//   - error: config lookup failure.
func (s Service) readInto(
	ctx context.Context,
	gitURL string,
	key string,
	apply func(string),
) error {
	value, found, err := s.readKey(ctx, key, gitURL)
	if err != nil {
		return err
	}

	if found {
		apply(value)
	}

	return nil
}

// readKey returns one trimmed config value.
//
// A non-nil error is returned and is not treated as an unset key.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - key: full git config key.
//   - gitURL: Git remote URL matched by git config.
//
// Returns:
//   - string: trimmed value.
//   - bool: true when the key is set.
//   - error: config lookup failure, or a nil reader.
func (s Service) readKey(
	ctx context.Context,
	key string,
	gitURL string,
) (string, bool, error) {
	if s.Deps.Config == nil {
		return "", false, nil
	}

	value, found, err := s.Deps.Config.Get(ctx, key, gitURL)
	if err != nil {
		return "", false, fmt.Errorf("read %s: %w", key, err)
	}

	return strings.TrimSpace(value), found, nil
}

// readOverrides loads every oauth git config key for gitURL.
//
// Each key maps to a small setter rather than being read into a temporary, so
// adding a key means adding one table row instead of a field, a row, and a
// separate assignment.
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

	for _, setter := range overrideSetters(&overrides) {
		err := s.readInto(ctx, gitURL, setter.key, setter.apply)
		if err != nil {
			return configOverrides{}, err
		}
	}

	return overrides, nil
}

// readScopedKey returns one trimmed config value that was set for a URL.
//
// Parameters:
//   - ctx: cancellation and request scope.
//   - key: full git config key that has a value for gitURL.
//   - gitURL: Git remote URL matched by git config.
//
// Returns:
//   - string: trimmed value.
//   - bool: true when a scoped key is set.
//   - error: config lookup failure.
func (s Service) readScopedKey(
	ctx context.Context,
	key string,
	gitURL string,
) (string, bool, error) {
	value, found, err := s.Deps.Config.GetScoped(ctx, key, gitURL)
	if err != nil {
		return "", false, fmt.Errorf("read scope of %s: %w", key, err)
	}

	return strings.TrimSpace(value), found, nil
}

// overrideSetters describes every key readOverrides loads.
//
// The order is the order the keys are read in, which is the order they are
// listed in the flag documentation.
//
// Parameters:
//   - overrides: destination that each setter writes to.
//
// Returns:
//   - []overrideSetter: one setter per configurable key.
func overrideSetters(overrides *configOverrides) []overrideSetter {
	return []overrideSetter{
		{key: keyClientID, apply: func(value string) {
			overrides.ClientID = value
			overrides.ClientIDFound = true
		}},
		{key: keyClientSecret, apply: func(value string) {
			overrides.ClientSecret = value
			overrides.ClientSecretFound = true
		}},
		{key: keyScopes, apply: func(value string) {
			overrides.Scopes = value
			overrides.ScopesFound = true
		}},
		{key: keyAuthURL, apply: func(value string) {
			overrides.AuthURL = value
			overrides.AuthURLFound = true
		}},
		{key: keyTokenURL, apply: func(value string) {
			overrides.TokenURL = value
			overrides.TokenURLFound = true
		}},
		{key: keyDeviceAuthURL, apply: func(value string) {
			overrides.DeviceAuthURL = value
			overrides.DeviceAuthURLFound = true
		}},
		{key: keyRedirectURL, apply: func(value string) {
			overrides.RedirectURL = value
			overrides.RedirectURLFound = true
		}},
		{key: keyExpiryMargin, apply: func(value string) {
			overrides.ExpiryMargin = value
			overrides.ExpiryMarginFound = true
		}},
	}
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
