// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang.org/x/oauth2"
)

// TestParseGitURLRejectsCleartext covers the transport guard.
//
// A token issued for an http remote would be sent in the clear, so the remote
// root itself is refused before any endpoint is derived from it.
func TestParseGitURLRejectsCleartext(t *testing.T) {
	t.Parallel()

	for _, gitURL := range []string{"http://git.example.com", "HTTP://git.example.com", "ftp://git.example.com"} {
		_, err := parseGitURL(gitURL)
		require.ErrorIs(t, err, errInsecureGitURL, "git URL %q", gitURL)
	}

	parsed, err := parseGitURL("https://git.example.com:8443")
	require.NoError(t, err)
	assert.Equal(t, "git.example.com:8443", parsed.Host)
}

// TestParseGitURLRejectsIncompleteURLs covers the shape checks.
func TestParseGitURLRejectsIncompleteURLs(t *testing.T) {
	t.Parallel()

	_, err := parseGitURL("://bad")
	require.ErrorIs(t, err, errParseGitURL)

	for _, gitURL := range []string{"", "git.example.com", "https://", "/path"} {
		_, err = parseGitURL(gitURL)
		require.ErrorIs(t, err, errMalformedGitURL, "git URL %q", gitURL)
	}
}

// TestHostFromGitURL keeps the port and drops everything else.
func TestHostFromGitURL(t *testing.T) {
	t.Parallel()

	host, err := hostFromGitURL("https://git.example.com:8443/group/repo.git")
	require.NoError(t, err)
	assert.Equal(t, "git.example.com:8443", host)

	_, err = hostFromGitURL("http://git.example.com")
	require.ErrorIs(t, err, errInsecureGitURL)
}

// TestAppendPathJoinsOnce checks a trailing slash on the root is not doubled.
func TestAppendPathJoinsOnce(t *testing.T) {
	t.Parallel()

	for _, root := range []string{"https://git.example.com", "https://git.example.com/", "https://git.example.com//"} {
		got, err := appendPath(root, "/oauth/token")
		require.NoError(t, err)
		assert.Equal(t, "https://git.example.com/oauth/token", got, "root %q", root)
	}

	_, err := appendPath("http://git.example.com", "/oauth/token")
	require.ErrorIs(t, err, errInsecureGitURL)
}

// TestEndpointForLeavesTheDeviceURLEmptyWithoutAPath covers families without
// the device grant.
func TestEndpointForLeavesTheDeviceURLEmptyWithoutAPath(t *testing.T) {
	t.Parallel()

	endpoint, err := endpointFor("https://git.example.com", "/a", "/t", "", oauth2.AuthStyleInParams)
	require.NoError(t, err)

	assert.Equal(t, "https://git.example.com/a", endpoint.AuthURL)
	assert.Equal(t, "https://git.example.com/t", endpoint.TokenURL)
	assert.Empty(t, endpoint.DeviceAuthURL)
	assert.Equal(t, oauth2.AuthStyleInParams, endpoint.AuthStyle)

	_, err = endpointFor("http://git.example.com", "/a", "/t", "/d", oauth2.AuthStyleInParams)
	require.ErrorIs(t, err, errInsecureGitURL)
}

// TestDeviceAuthURL covers the optional device path.
func TestDeviceAuthURL(t *testing.T) {
	t.Parallel()

	got, err := deviceAuthURL("https://git.example.com", "")
	require.NoError(t, err)
	assert.Empty(t, got)

	got, err = deviceAuthURL("https://git.example.com", "/device")
	require.NoError(t, err)
	assert.Equal(t, "https://git.example.com/device", got)

	_, err = deviceAuthURL("http://git.example.com", "/device")
	require.ErrorIs(t, err, errInsecureGitURL)
}

// TestRefusalHint checks only a refusal over changed scopes has a fix to name.
//
// The page is on the server that refused, so it follows the host and path of the
// sign-in address. Without a usual path the page is unknown, and a guess would
// send the user to the wrong place.
func TestRefusalHint(t *testing.T) {
	t.Parallel()

	const (
		changed = "a grant exists with different scope"
		unknown = "in your account settings on the forge"
	)

	tests := map[string]struct {
		authURL string
		reason  string
		want    string
	}{
		"changed scopes": {
			authURL: "https://git.example.com:8443/login/oauth/authorize",
			reason:  changed,
			want:    "at https://git.example.com:8443/user/settings/applications",
		},
		"under a path": {
			authURL: "https://example.com/git/login/oauth/authorize",
			reason:  changed,
			want:    "at https://example.com/git/user/settings/applications",
		},
		"under an escaped path": {
			authURL: "https://example.com/a%2Fb/login/oauth/authorize",
			reason:  changed,
			want:    "at https://example.com/a%2Fb/user/settings/applications",
		},
		"with a query": {
			authURL: "https://git.example.com/login/oauth/authorize?audience=git",
			reason:  changed,
			want:    "at https://git.example.com/user/settings/applications",
		},
		"with a password": {
			authURL: "https://user:secret@git.example.com/login/oauth/authorize",
			reason:  changed,
			want:    "at https://git.example.com/user/settings/applications",
		},
		"usual path only in the query": {
			authURL: "https://git.example.com/sso?next=/login/oauth/authorize",
			reason:  changed,
			want:    unknown,
		},
		"another path": {
			authURL: "https://git.example.com/oauth/authorize",
			reason:  changed,
			want:    unknown,
		},
		"malformed address": {
			authURL: "https://git.example.com/%zz/login/oauth/authorize",
			reason:  changed,
			want:    unknown,
		},
		"another reason": {
			authURL: "https://git.example.com/login/oauth/authorize",
			reason:  "cannot create a grant",
		},
		"no reason": {
			authURL: "https://git.example.com/login/oauth/authorize",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := Client{Endpoint: oauth2.Endpoint{AuthURL: tt.authURL}}
			got := client.RefusalHint(tt.reason)

			if tt.want == "" {
				assert.Empty(t, got)

				return
			}

			assert.Equal(t,
				"Revoke the earlier approval "+tt.want+", then run the command again.", got)
		})
	}
}

// TestSameHost covers case and the default port.
func TestSameHost(t *testing.T) {
	t.Parallel()

	assert.True(t, SameHost("git.example.com", "GIT.example.com"))
	assert.True(t, SameHost("git.example.com:443", "git.example.com"))
	assert.True(t, SameHost("[::1]", "[::1]:443"))
	assert.False(t, SameHost("git.example.com:8443", "git.example.com"))
	assert.False(t, SameHost("git.example.com", "codeberg.org"))
	assert.False(t, SameHost("", "git.example.com"))
}

// TestPublishedEndpointRejectsUnusableURLs covers endpoints that do not parse
// or are not absolute.
func TestPublishedEndpointRejectsUnusableURLs(t *testing.T) {
	t.Parallel()

	base := Metadata{
		AuthorizationEndpoint:       "https://git.example.com/authorize",
		TokenEndpoint:               "https://git.example.com/token",
		DeviceAuthorizationEndpoint: "https://git.example.com/device",
	}

	endpoint, err := publishedEndpoint(KindGitLab, "git.example.com", base)
	require.NoError(t, err)
	assert.Equal(t, base.DeviceAuthorizationEndpoint, endpoint.DeviceAuthURL)

	unparseable := base
	unparseable.TokenEndpoint = "https://git.example.com/%zz"

	_, err = publishedEndpoint(KindGitLab, "git.example.com", unparseable)
	require.ErrorIs(t, err, errParseGitURL)

	relative := base
	relative.AuthorizationEndpoint = "/authorize"

	_, err = publishedEndpoint(KindGitLab, "git.example.com", relative)
	require.ErrorIs(t, err, errMalformedGitURL, "a relative endpoint has no host")
}

// TestAuthStyleFor sends Gitea-layout credentials in the request body.
func TestAuthStyleFor(t *testing.T) {
	t.Parallel()

	for _, kind := range []Kind{KindGitea, KindForgejo} {
		assert.Equal(t, oauth2.AuthStyleInParams, authStyleFor(kind), "kind %s", kind)
	}

	for _, kind := range []Kind{KindGitHub, KindGitHubEnterprise, KindGitLab, KindBitbucket, KindUnknown} {
		assert.Equal(t, oauth2.AuthStyleAutoDetect, authStyleFor(kind), "kind %s", kind)
	}
}

// TestPublicClientIDForOnlyGiteaFamilies checks no other family gains an ID.
//
// The shared ID exists only on servers that register it. Sending it anywhere
// else would present an application the forge has never heard of.
func TestPublicClientIDForOnlyGiteaFamilies(t *testing.T) {
	t.Parallel()

	for kind := KindUnknown; int(kind) < kindCount; kind++ {
		want := ""
		if kind == KindGitea || kind == KindForgejo {
			want = universalGiteaClientID
		}

		assert.Equal(t, want, publicClientIDFor(kind), "kind %s", kind)
	}
}

// TestCloneClientIsolatesScopes checks a copy cannot rewrite its source.
func TestCloneClientIsolatesScopes(t *testing.T) {
	t.Parallel()

	original := Client{Host: "git.example.com", Scopes: []string{"a", "b"}}
	copied := cloneClient(original)
	copied.Scopes[0] = "changed"

	assert.Equal(t, "a", original.Scopes[0])
}

// TestNewClientShipsNoSecret checks the constructor cannot carry one.
//
// A secret may only come from the operator's Git config, so every client this
// package builds starts without one, with PKCE on and the family's scopes.
func TestNewClientShipsNoSecret(t *testing.T) {
	t.Parallel()

	client := newClient("git.example.com", KindGitLab, oauth2.Endpoint{}, true)

	assert.Empty(t, client.ClientSecret)
	assert.True(t, client.PKCE)
	assert.True(t, client.DeviceFlow)
	assert.Equal(t, KindGitLab.profile().scopes, client.Scopes)

	client.Scopes[0] = "changed"
	assert.Equal(t, scopeReadRepository, KindGitLab.profile().scopes[0], "the scope slice is copied")
}

// TestFromMetadataReportsDeviceSupportFromTheDocument covers the device flag.
func TestFromMetadataReportsDeviceSupportFromTheDocument(t *testing.T) {
	t.Parallel()

	meta := Metadata{
		Issuer:                "https://git.example.com",
		AuthorizationEndpoint: "https://git.example.com/authorize",
		TokenEndpoint:         "https://git.example.com/token",
	}

	client, found, err := FromMetadata(KindGitea, "git.example.com", meta)
	require.NoError(t, err)
	require.True(t, found)
	assert.False(t, client.DeviceFlow)
	assert.Equal(t, oauth2.AuthStyleInParams, client.Endpoint.AuthStyle)

	meta.DeviceAuthorizationEndpoint = "https://git.example.com/device"

	client, _, err = FromMetadata(KindGitea, "git.example.com", meta)
	require.NoError(t, err)
	assert.True(t, client.DeviceFlow)
}
