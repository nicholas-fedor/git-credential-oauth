// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
)

// Kind identifies a Git hosting forge family.
//
// The zero value is [KindUnknown], so an unclassified host is never mistaken
// for a recognized family.
type Kind int

// setupHint names where an operator registers an OAuth application for a
// family.
type setupHint uint8

// secretUse says what a family does with an application's client secret.
type secretUse uint8

// endpointPaths are the OAuth endpoints of a self-hosted family, as paths under
// the Git remote root.
type endpointPaths struct {
	// authorize is the page where a user approves a sign-in.
	authorize string

	// token is the token endpoint.
	token string

	// device is the device authorization endpoint, or empty when the family has no
	// device grant.
	device string
}

// kindProfile holds what distinguishes one forge family from another.
//
// A zero field is the default, so a family that behaves like the others needs
// no entry at all.
type kindProfile struct {
	// loginHint is the authorization-URL query key for a username hint.
	loginHint string

	// username is the Git username the family needs beside a token. It is empty for
	// a family that ignores the username.
	username string

	// clientID is the application the family's servers register for this helper
	// themselves. It is empty when an operator has to register one.
	clientID string

	// paths locate the endpoints. They are empty for a family that cannot be
	// deployed off the vendor cloud.
	paths endpointPaths

	// scopes are the access Git needs, in the family's own scope names.
	scopes []string

	// foreignScopes are another family's names for the same access, which operators
	// set by mistake. The warning about them names Gitea, Forgejo and GitLab, so an
	// entry for another family needs new wording there.
	foreignScopes []string

	// setup selects the registration guidance for the family.
	setup setupHint

	// bearer marks families whose tokens can be sent as a Bearer credential.
	bearer bool

	// secret says whether the family's application comes with a client secret, and
	// whether the browser grant can do without it.
	secret secretUse
}

const (
	// KindUnknown is an unrecognized host.
	KindUnknown Kind = iota

	// KindGitHub is the public github.com host.
	KindGitHub

	// KindGitHubEnterprise is a self-hosted GitHub Enterprise Server.
	KindGitHubEnterprise

	// KindGitLab is a self-hosted or public GitLab instance.
	KindGitLab

	// KindGitea is a Gitea or Forgejo host.
	KindGitea

	// KindBitbucket is the public bitbucket.org host.
	KindBitbucket

	// KindGoogleSource is a googlesource.com host.
	KindGoogleSource
)

// kindCount is one past the last declared kind.
//
// It is a plain int because it bounds a sum and an array length, and is never
// itself a valid kind.
const kindCount = int(KindGoogleSource) + 1

const (
	// setupRegister tells the operator to register an application, without
	// naming a page, because the family has no known registration form.
	setupRegister setupHint = iota

	// setupGitHub points at the github.com application form.
	setupGitHub

	// setupGitHubEnterprise points at the application form on the instance.
	setupGitHubEnterprise

	// setupGitLab points at the GitLab application form on the instance.
	setupGitLab

	// setupBitbucket points at the Bitbucket workspace's OAuth consumers.
	setupBitbucket

	// setupGoogle points at the Google Cloud console clients page.
	setupGoogle
)

const (
	// secretNone means a correctly registered application has no client secret.
	secretNone secretUse = iota

	// secretOptional means the application has a client secret, but the forge
	// documents it as optional.
	secretOptional

	// secretRequired means the forge refuses the browser grant without the client
	// secret.
	secretRequired
)

// kindProfiles holds every fact that differs between forge families.
//
// Keeping these together makes adding a family one entry, and leaves no switch
// elsewhere that could give a new family the wrong behavior.
//
// Index is the Kind value, so a missing entry fails the table test rather than
// silently defaulting.
//
//nolint:exhaustruct_v5 // Every family overrides only the facts that differ.
var kindProfiles = [kindCount]kindProfile{
	KindUnknown: {},
	KindGitHub: {
		loginHint: loginParamGitHub,
		scopes:    []string{scopeRepo, scopeGist, scopeWorkflow},
		setup:     setupGitHub,
		secret:    secretRequired,
	},
	KindGitHubEnterprise: {
		loginHint: loginParamGitHub,
		scopes:    []string{scopeRepo, scopeGist, scopeWorkflow},
		setup:     setupGitHubEnterprise,
		secret:    secretRequired,
		paths: endpointPaths{
			authorize: pathOAuthAuthorize,
			token:     pathOAuthAccessToken,
			device:    pathGitHubDevice,
		},
	},
	KindGitLab: {
		scopes: []string{scopeReadRepository, scopeWriteRepository},
		setup:  setupGitLab,
		paths: endpointPaths{
			authorize: pathGitLabAuthorize,
			token:     pathGitLabToken,
			device:    pathGitLabDevice,
		},
	},
	KindGitea: {
		clientID:      universalGiteaClientID,
		scopes:        []string{scopeReadRepoColon, scopeWriteRepoColon},
		foreignScopes: []string{scopeReadRepository, scopeWriteRepository},
		bearer:        true,
		paths: endpointPaths{
			authorize: pathOAuthAuthorize,
			token:     pathOAuthAccessToken,
			device:    "",
		},
	},
	KindBitbucket: {
		username: usernameTokenAuth,
		scopes:   []string{scopeBitbucketRepo, scopeBitbucketWrite},
		setup:    setupBitbucket,
		bearer:   true,
		secret:   secretRequired,
	},
	KindGoogleSource: {
		loginHint: loginParamGoogle,
		scopes:    []string{scopeGerrit},
		setup:     setupGoogle,
		bearer:    true,
		secret:    secretOptional,
	},
}

// kindNames holds the identifier name of every declared kind, indexed by value.
var kindNames = [kindCount]string{
	KindUnknown:          "KindUnknown",
	KindGitHub:           "KindGitHub",
	KindGitHubEnterprise: "KindGitHubEnterprise",
	KindGitLab:           "KindGitLab",
	KindGitea:            "KindGitea",
	KindBitbucket:        "KindBitbucket",
	KindGoogleSource:     "KindGoogleSource",
}

// DefaultUsername returns the Git username to emit when the caller omitted one.
//
// Returns:
//   - string: x-token-auth for Bitbucket, otherwise the placeholder oauth2.
func (k Kind) DefaultUsername() string {
	username := k.profile().username
	if username == "" {
		return usernameCredentialOAuth2
	}

	return username
}

// ForeignScopes returns the scopes that contain another family's scope name.
//
// Parameters:
//   - scopes: configured scope names.
//
// Returns:
//   - []string: matching scopes in the given order. Nil when there are none.
func (k Kind) ForeignScopes(scopes []string) []string {
	names := k.profile().foreignScopes

	var matched []string

	for _, scope := range scopes {
		if slices.ContainsFunc(names, func(name string) bool { return strings.Contains(scope, name) }) {
			matched = append(matched, scope)
		}
	}

	return matched
}

// IsSelfHosted reports whether endpoints can be derived for the family.
//
// A self-hosted family derives its authorization and token endpoints from the
// Git remote root, so an operator does not have to register an application
// before the endpoints are known.
//
// Returns:
//   - bool: true for a self-hosted family.
func (k Kind) IsSelfHosted() bool {
	return k.profile().paths.authorize != ""
}

// LoginHintParam returns the authorization-URL query key for a username hint.
//
// Parameters:
//   - k: forge family.
//
// Returns:
//   - string: query key, or an empty string when the family takes no hint.
func (k Kind) LoginHintParam() string {
	return k.profile().loginHint
}

// String returns the identifier name of the kind.
//
// The name matches the Go constant, so a log line and a debugger agree.
//
// Returns:
//   - string: constant name, or the numeric form for an undeclared value.
func (k Kind) String() string {
	if k < 0 || int(k) >= kindCount {
		return "Kind(" + strconv.Itoa(int(k)) + ")"
	}

	return kindNames[k]
}

// Sum returns one past the largest declared kind.
//
// It exists so the checksum linter can verify that every constant added to
// this file is accounted for.
//
// Returns:
//   - int: exclusive upper bound on every declared kind.
func (k Kind) Sum() int {
	return kindCount
}

// SupportsBearerToken reports whether the family accepts a Bearer credential.
//
// Returns:
//   - bool: true for Gitea, Bitbucket, and Google Source.
func (k Kind) SupportsBearerToken() bool {
	return k.profile().bearer
}

// profile returns the facts recorded for k.
//
// An out-of-range kind yields the zero profile, so an undeclared value behaves
// like KindUnknown rather than panicking.
//
// Parameters:
//   - k: forge family.
//
// Returns:
//   - kindProfile: recorded facts for k.
func (k Kind) profile() kindProfile {
	if k < 0 || int(k) >= kindCount {
		return kindProfile{}
	}

	return kindProfiles[k]
}

// endpointAt returns the endpoints of a server.
//
// Parameters:
//   - root: absolute Git remote root. A trailing slash is ignored.
//
// Returns:
//   - oauth2.Endpoint: endpoints under root. The device URL is empty for a family
//     without a device grant.
func (p endpointPaths) endpointAt(root string) oauth2.Endpoint {
	root = strings.TrimRight(root, "/")

	endpoint := oauth2.Endpoint{
		AuthURL:       root + p.authorize,
		DeviceAuthURL: "",
		TokenURL:      root + p.token,
		AuthStyle:     oauth2.AuthStyleAutoDetect,
	}

	if p.device != "" {
		endpoint.DeviceAuthURL = root + p.device
	}

	return endpoint
}

// rootOf returns the root address of the server that authURL belongs to.
//
// Only the host and path of authURL are used. A query or password in it is left
// out, so neither reaches a message or a request.
//
// Parameters:
//   - authURL: authorization endpoint.
//
// Returns:
//   - string: https address without a trailing slash.
//   - bool: false when the path of authURL does not end with the family's
//     authorization path, or the family has none.
func (p endpointPaths) rootOf(authURL string) (string, bool) {
	parsed, err := url.Parse(authURL)
	if err != nil || p.authorize == "" {
		return "", false
	}

	root, usual := strings.CutSuffix(parsed.EscapedPath(), p.authorize)
	if !usual {
		return "", false
	}

	return httpsurl.Scheme + "://" + parsed.Host + root, true
}
