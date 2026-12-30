// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
)

// Client is the OAuth application registered for one Git host.
type Client struct {
	Host         string
	ClientID     string
	ClientSecret string
	Endpoint     oauth2.Endpoint
	Scopes       []string
	Kind         Kind
	PKCE         bool

	// SecretRequired reports that the token endpoint refuses the browser grant
	// without a client secret.
	SecretRequired bool
}

const (
	// usePKCE is set on every derived and built-in client. The authorization
	// code exchange always sends an S256 challenge.
	usePKCE = true

	// pathOAuthAuthorize is the authorization path of Gitea, Forgejo, and GitHub
	// Enterprise.
	pathOAuthAuthorize = "/login/oauth/authorize"
	// pathOAuthAccessToken is the token path of Gitea, Forgejo, and GitHub
	// Enterprise.
	pathOAuthAccessToken = "/login/oauth/access_token"
	// pathGiteaApprovals is the Gitea and Forgejo page where a user revokes an
	// application they approved.
	pathGiteaApprovals = "/user/settings/applications"
	// pathGitHubDevice is the GitHub Enterprise device-authorization path.
	pathGitHubDevice = "/login/device/code"
	// pathGitLabAuthorize is the GitLab authorization path.
	pathGitLabAuthorize = "/oauth/authorize"
	// pathGitLabToken is the GitLab token path.
	pathGitLabToken = "/oauth/token"
	// pathGitLabDevice is the GitLab device-authorization path.
	pathGitLabDevice = "/oauth/authorize_device"
	// universalGiteaClientID is the application Gitea and Forgejo register for
	// this helper themselves.
	//
	// It is the one client ID this program carries. Both servers create the
	// application at startup under the name git-credential-oauth, with the
	// loopback redirect, unless an administrator removes it from the instance's
	// default applications. It belongs to the instance rather than to anyone's
	// account, so using it presents this helper as nothing but itself.
	universalGiteaClientID = "a4792ccc-144e-407e-86c9-5e7d8d9c3269"

	// reasonScopeChanged is the reason Gitea and Forgejo send when the user
	// approved the application earlier with other scopes.
	reasonScopeChanged = "a grant exists with different scope"

	// schemeHTTPS is the only transport a remote may use. A cleartext scheme
	// would carry the token in the open, which RFC 9700 section 2.6 forbids.
	schemeHTTPS = "https"

	// defaultPortSuffix ends a host that spells out the default https port.
	defaultPortSuffix = ":443"
)

var (
	// errNotSelfHosted is returned when endpoints cannot be derived for a kind.
	errNotSelfHosted = errors.New("kind is not self-hosted")
	// errMalformedURL is returned when a URL has no scheme or host.
	errMalformedURL = errors.New("URL is malformed")
	// errParseURL wraps a URL parse failure.
	errParseURL = errors.New("parse URL")
	// errInsecureURL is returned when a URL is not https.
	errInsecureURL = errors.New("URL must use https")
	// errForeignEndpoint is returned when a published endpoint is on a host
	// other than the Git host.
	errForeignEndpoint = errors.New("published endpoint is on another host")
)

// MissingKeys names the Git config keys that a sign-in still needs.
//
// A missing secret alone leaves the client usable, because the device grant needs
// none. It is named beside other keys when the forge requires it, or when the
// application is yet to be registered and comes with one.
//
// Parameters:
//   - gitURL: Git remote URL used as the credential section, such as
//     https://gitlab.example.com.
//
// Returns:
//   - []string: full key names, or nil when a sign-in can start.
func (c Client) MissingKeys(gitURL string) []string {
	if c.ClientID != "" && c.Endpoint.AuthURL != "" && c.Endpoint.TokenURL != "" {
		return nil
	}

	unregistered := c.ClientID == ""
	needsSecret := c.SecretRequired ||
		unregistered && c.Kind.profile().secret != secretNone

	settings := []struct {
		key     string
		missing bool
	}{
		{key: credential.ConfigClientID, missing: unregistered},
		{key: credential.ConfigClientSecret, missing: needsSecret && c.ClientSecret == ""},
		{key: credential.ConfigAuthURL, missing: c.Endpoint.AuthURL == ""},
		{key: credential.ConfigTokenURL, missing: c.Endpoint.TokenURL == ""},
	}

	var keys []string

	for _, setting := range settings {
		if setting.missing {
			keys = append(keys, credential.ScopedConfigKey(setting.key, gitURL))
		}
	}

	return keys
}

// RefusalHint returns operator instructions when the server refuses a sign-in.
//
// Only a refusal over changed scopes has a fix to name. Forgejo, and Gitea
// before 28.1, refuse other scopes until the user revokes the earlier approval.
//
// Parameters:
//   - reason: explanation the server sent with the refusal.
//
// Returns:
//   - hint: where to revoke the earlier approval, or empty for any other reason.
func (c Client) RefusalHint(reason string) string {
	if reason != reasonScopeChanged {
		return ""
	}

	where := "in your account settings on the forge"
	if page := c.approvalsPage(); page != "" {
		where = "at " + page
	}

	return "Revoke the earlier approval " + where + ", then run the command again."
}

// approvalsPage returns the address of the Gitea or Forgejo page where a user
// revokes an application.
//
// Returns:
//   - string: page address, or empty when the sign-in path is not the usual one.
func (c Client) approvalsPage() string {
	root, usual := KindGitea.profile().paths.rootOf(c.Endpoint.AuthURL)
	if !usual {
		return ""
	}

	return root + pathGiteaApprovals
}

// Derive builds an OAuth client for a self-hosted forge rooted at gitURL.
//
// Only a Gitea client is complete. The other families have no client ID until
// an operator registers an application and sets the credential keys.
//
// Endpoints are the ones this family is known to use. A provider that
// publishes RFC 8414 metadata may move them, so callers that can make a request
// should run [Discover] and prefer the published endpoints.
//
// Parameters:
//   - kind: forge family. Only self-hosted kinds succeed.
//   - gitURL: absolute Git remote root, such as https://gitlab.example.com.
//
// Returns:
//   - Client: derived client, with Host set from gitURL.
//   - error: kind is not self-hosted, or gitURL is not an absolute https URL.
func Derive(kind Kind, gitURL string) (Client, error) {
	if !kind.IsSelfHosted() {
		return Client{}, fmt.Errorf("kind %s: %w", kind, errNotSelfHosted)
	}

	host, err := hostFromURL(gitURL)
	if err != nil {
		return Client{}, err
	}

	return newClient(host, kind, kind.profile().paths.endpointAt(gitURL)), nil
}

// FromMetadata builds a client from published authorization server metadata.
//
// RFC 9700 section 2.6 recommends using this metadata when a provider publishes
// it, and names misconfigured endpoint URLs as the reason: an endpoint recorded
// for the wrong host belongs to somebody else. Taking the endpoints from the
// provider removes that class of mistake.
//
// Every published endpoint must be on host. A provider whose endpoints are
// elsewhere needs the operator to name them in Git config.
//
// A document can list the device grant without naming its endpoint, as GitLab's
// does. The family's usual device path then applies, under the same root as the
// authorization endpoint.
//
// Parameters:
//   - kind: forge family.
//   - host: Git hostname, including a port when present.
//   - meta: published metadata.
//
// Returns:
//   - client: client using the published endpoints.
//   - error: non-nil when the authorization or token endpoint is missing, or
//     when a published endpoint is not https or is on another host.
func FromMetadata(kind Kind, host string, meta Metadata) (Client, error) {
	if meta.AuthorizationEndpoint == "" || meta.TokenEndpoint == "" {
		return Client{}, errMetadataEndpoints
	}

	paths := kind.profile().paths

	// The issuer is not used as the root, because GitLab can name an http issuer
	// beside https endpoints when a proxy handles TLS.
	root, usual := paths.rootOf(meta.AuthorizationEndpoint)
	if usual && meta.DeviceAuthorizationEndpoint == "" && meta.supportsDeviceGrant() {
		meta.DeviceAuthorizationEndpoint = paths.endpointAt(root).DeviceAuthURL
	}

	endpoint, err := publishedEndpoint(host, meta)
	if err != nil {
		return Client{}, err
	}

	client := newClient(host, kind, endpoint)

	client.PKCE = meta.SupportsPKCES256()

	return client, nil
}

// SameHost reports whether two hosts name the same https server.
//
// Case is ignored, and a host with no port matches the same host on port 443.
//
// Parameters:
//   - first: hostname, including a port when present.
//   - second: hostname, including a port when present.
//
// Returns:
//   - bool: true when both name one server.
func SameHost(first, second string) bool {
	return canonicalHost(first) == canonicalHost(second)
}

// canonicalHost returns the one spelling used to compare https hosts.
//
// Parameters:
//   - host: hostname, including a port when present.
//
// Returns:
//   - string: lowercase host without port 443. Any other port is kept.
func canonicalHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, defaultPortSuffix))
}

// publishedEndpoint converts a metadata document into an endpoint.
//
// Only https endpoints are accepted. The authorization response carries the
// token, so a cleartext endpoint would send it in the open, which RFC 9700
// section 2.6 forbids.
//
// Only endpoints on host are accepted. Every Gitea and Forgejo server knows
// this helper by the same client ID, so a hostile server could publish another
// server's consent page beside its own token endpoint, and receive a code that
// the other server honors. This is the mix-up attack in RFC 9700 section 4.4.
//
// Parameters:
//   - host: Git hostname, including a port when present.
//   - meta: published metadata.
//
// Returns:
//   - oauth2.Endpoint: validated endpoint.
//   - error: non-nil when a published endpoint is not https or is on another
//     host.
func publishedEndpoint(host string, meta Metadata) (oauth2.Endpoint, error) {
	for _, endpoint := range []string{
		meta.AuthorizationEndpoint,
		meta.TokenEndpoint,
		meta.DeviceAuthorizationEndpoint,
	} {
		if endpoint == "" {
			continue
		}

		endpointHost, err := hostFromURL(endpoint)
		if err != nil {
			return oauth2.Endpoint{}, fmt.Errorf("published endpoint: %w", err)
		}

		if !SameHost(endpointHost, host) {
			return oauth2.Endpoint{}, fmt.Errorf(
				"%w: %q is not on %q",
				errForeignEndpoint,
				endpoint,
				host,
			)
		}
	}

	return oauth2.Endpoint{
		AuthURL:       meta.AuthorizationEndpoint,
		TokenURL:      meta.TokenEndpoint,
		DeviceAuthURL: meta.DeviceAuthorizationEndpoint,
		AuthStyle:     oauth2.AuthStyleAutoDetect,
	}, nil
}

// cloneClient returns a client whose scope slice is independent of client.
//
// The returned value is a shallow copy except for Scopes, which is cloned.
//
// Parameters:
//   - client: registry client to copy.
//
// Returns:
//   - Client: copy that does not share the scope slice.
func cloneClient(client Client) Client {
	client.Scopes = slices.Clone(client.Scopes)

	return client
}

// hostFromURL returns the host of an absolute https URL.
//
// The host includes a port when one is present.
//
// Parameters:
//   - rawURL: Git remote root or published endpoint.
//
// Returns:
//   - string: URL host.
//   - error: the URL is not absolute or not https.
func hostFromURL(rawURL string) (string, error) {
	parsed, err := parseHTTPSURL(rawURL)
	if err != nil {
		return "", err
	}

	return parsed.Host, nil
}

// parseHTTPSURL parses a URL and rejects one that is not absolute.
//
// Both scheme and host are required. A cleartext http scheme is rejected too:
// RFC 9700 section 2.6 forbids transmitting an authorization response over an
// unencrypted connection, and a remote of http:// would send the token in the
// clear. RFC 8252 section 7.3 permits http only for the loopback redirect,
// which is built locally and never comes through here.
//
// Parameters:
//   - rawURL: Git remote root or published endpoint to parse.
//
// Returns:
//   - *[url.URL]: parsed absolute https URL.
//   - error: parse failure, a missing scheme or host, or a non-https scheme.
func parseHTTPSURL(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errParseURL, err)
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("%w: %q", errMalformedURL, rawURL)
	}

	if parsed.Scheme != schemeHTTPS {
		return nil, fmt.Errorf(
			"%w: %q uses %q",
			errInsecureURL, rawURL, parsed.Scheme,
		)
	}

	return parsed, nil
}

// newClient fills every Client field so callers cannot forget one.
//
// PKCE is always enabled. The client secret is always empty: this program
// carries no application secret, so one can only arrive from the operator's
// Git config. The family decides the scopes, and the client ID where its servers
// register an application themselves.
//
// Parameters:
//   - host: Git host, including a port when present.
//   - kind: forge family.
//   - endpoint: OAuth endpoints. An empty device URL means the host has no device
//     grant.
//
// Returns:
//   - Client: filled client with PKCE enabled and no secret.
func newClient(host string, kind Kind, endpoint oauth2.Endpoint) Client {
	profile := kind.profile()

	return Client{
		Host:         host,
		Kind:         kind,
		ClientID:     profile.clientID,
		ClientSecret: "",
		Scopes:       slices.Clone(profile.scopes),
		Endpoint:     endpoint,
		PKCE:         usePKCE,

		SecretRequired: profile.secret == secretRequired,
	}
}
