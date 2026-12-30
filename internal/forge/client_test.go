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

	endpoint, err := publishedEndpoint("git.example.com", base)
	require.NoError(t, err)
	assert.Equal(t, base.DeviceAuthorizationEndpoint, endpoint.DeviceAuthURL)

	unparseable := base
	unparseable.TokenEndpoint = "https://git.example.com/%zz"

	_, err = publishedEndpoint("git.example.com", unparseable)
	require.ErrorIs(t, err, errParseGitURL)

	relative := base
	relative.AuthorizationEndpoint = "/authorize"

	_, err = publishedEndpoint("git.example.com", relative)
	require.ErrorIs(t, err, errMalformedGitURL, "a relative endpoint has no host")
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

	client := newClient("git.example.com", KindGitLab, oauth2.Endpoint{})

	assert.Empty(t, client.ClientSecret)
	assert.True(t, client.PKCE)
	assert.Equal(t, KindGitLab.profile().scopes, client.Scopes)

	client.Scopes[0] = "changed"
	assert.Equal(t, scopeReadRepository, KindGitLab.profile().scopes[0], "the scope slice is copied")
}

// TestFromMetadataFindsTheDeviceEndpoint checks when the family's usual device
// endpoint fills in for one the document does not name.
func TestFromMetadataFindsTheDeviceEndpoint(t *testing.T) {
	t.Parallel()

	const (
		authorize = "https://git.example.com/oauth/authorize"
		usual     = "https://git.example.com/oauth/authorize_device"
	)

	tests := map[string]struct {
		issuer    string
		authorize string
		device    string
		want      string
		grants    []string
		kind      Kind
	}{
		"GitLab's name for the grant": {
			kind:      KindGitLab,
			authorize: authorize,
			grants:    []string{"authorization_code", "client_credentials", "device_code", "refresh_token"},
			want:      usual,
		},
		"standard name for the grant": {
			kind:      KindGitLab,
			authorize: authorize,
			grants:    []string{"urn:ietf:params:oauth:grant-type:device_code"},
			want:      usual,
		},
		"server on a port and under a path": {
			kind:      KindGitLab,
			authorize: "https://git.example.com:443/gitlab/oauth/authorize",
			grants:    []string{"device_code"},
			want:      "https://git.example.com:443/gitlab/oauth/authorize_device",
		},
		"http issuer beside https endpoints": {
			kind:      KindGitLab,
			issuer:    "http://git.example.com",
			authorize: authorize,
			grants:    []string{"device_code"},
			want:      usual,
		},
		"query on the authorization endpoint": {
			kind:      KindGitLab,
			authorize: authorize + "?tenant=1",
			grants:    []string{"device_code"},
			want:      usual,
		},
		"usual path only in a query": {
			kind:      KindGitLab,
			authorize: "https://git.example.com/start?next=/oauth/authorize",
			grants:    []string{"device_code"},
			want:      "",
		},
		"usual path only in a fragment": {
			kind:      KindGitLab,
			authorize: "https://git.example.com/start#/oauth/authorize",
			grants:    []string{"device_code"},
			want:      "",
		},
		"unusual authorization path": {
			kind:      KindGitLab,
			authorize: "https://git.example.com/custom/authorize",
			grants:    []string{"device_code"},
			want:      "",
		},
		"published endpoint": {
			kind:      KindGitLab,
			authorize: authorize,
			device:    "https://git.example.com/custom/device",
			grants:    []string{"device_code"},
			want:      "https://git.example.com/custom/device",
		},
		"grant not listed": {
			kind:      KindGitLab,
			authorize: authorize,
			grants:    []string{"authorization_code", "refresh_token"},
			want:      "",
		},
		"no list of grants": {
			kind:      KindGitLab,
			authorize: authorize,
			grants:    nil,
			want:      "",
		},
		"family without the grant": {
			kind:      KindGitea,
			authorize: authorize,
			grants:    []string{"device_code"},
			want:      "",
		},
		"unrecognized family": {
			kind:      KindUnknown,
			authorize: authorize,
			grants:    []string{"device_code"},
			want:      "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, found, err := FromMetadata(tt.kind, "git.example.com", Metadata{
				Issuer:                      tt.issuer,
				AuthorizationEndpoint:       tt.authorize,
				TokenEndpoint:               "https://git.example.com/oauth/token",
				DeviceAuthorizationEndpoint: tt.device,
				GrantTypesSupported:         tt.grants,
			})
			require.NoError(t, err)
			require.True(t, found)
			assert.Equal(t, tt.want, client.Endpoint.DeviceAuthURL)
		})
	}
}

// TestMissingKeys checks that every missing key is named and no key that is set.
func TestMissingKeys(t *testing.T) {
	t.Parallel()

	const (
		gitURL = "https://git.example.com:8443"
		prefix = "credential." + gitURL + "."
	)

	endpoint := oauth2.Endpoint{
		AuthURL:  gitURL + "/authorize",
		TokenURL: gitURL + "/token",
	}

	tests := map[string]struct {
		change func(*Client)
		want   []string
		kind   Kind
	}{
		"nothing is set on an unknown host": {
			change: func(c *Client) { c.Endpoint = oauth2.Endpoint{} },
			want:   []string{"oauthClientId", "oauthAuthURL", "oauthTokenURL"},
		},
		"only the client ID is set on an unknown host": {
			change: func(c *Client) {
				c.ClientID = "id"
				c.Endpoint = oauth2.Endpoint{}
			},
			want: []string{"oauthAuthURL", "oauthTokenURL"},
		},
		"only the token endpoint is missing": {
			change: func(c *Client) {
				c.ClientID = "id"
				c.Endpoint.TokenURL = ""
			},
			want: []string{"oauthTokenURL"},
		},
		"only the authorization endpoint is missing": {
			change: func(c *Client) {
				c.ClientID = "id"
				c.Endpoint.AuthURL = ""
			},
			want: []string{"oauthAuthURL"},
		},
		"the application has no secret": {
			kind: KindGitLab,
			want: []string{"oauthClientId"},
		},
		"the application comes with a required secret": {
			kind: KindGitHub,
			want: []string{"oauthClientId", "oauthClientSecret"},
		},
		"the application comes with an optional secret": {
			kind: KindGoogleSource,
			want: []string{"oauthClientId", "oauthClientSecret"},
		},
		"the secret is already set": {
			kind:   KindGitHub,
			change: func(c *Client) { c.ClientSecret = "secret" },
			want:   []string{"oauthClientId"},
		},
		"a required secret is missing beside an endpoint": {
			kind: KindGitHub,
			change: func(c *Client) {
				c.ClientID = "id"
				c.Endpoint.AuthURL = ""
			},
			want: []string{"oauthClientSecret", "oauthAuthURL"},
		},
		"an optional secret is missing beside an endpoint": {
			kind: KindGoogleSource,
			change: func(c *Client) {
				c.ClientID = "id"
				c.Endpoint.AuthURL = ""
			},
			want: []string{"oauthAuthURL"},
		},
		"a required secret alone does not stop a sign-in": {
			kind:   KindGitHub,
			change: func(c *Client) { c.ClientID = "id" },
		},
		"the server registers the application": {
			kind: KindGitea,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := newClient("git.example.com:8443", tt.kind, endpoint)
			if tt.change != nil {
				tt.change(&client)
			}

			var want []string
			for _, key := range tt.want {
				want = append(want, prefix+key)
			}

			assert.Equal(t, want, client.MissingKeys(gitURL))
		})
	}
}
