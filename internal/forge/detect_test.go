// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang.org/x/oauth2"
)

// TestDetectUsesRegistryBeforePrefix checks the detection order.
//
// github.com matches the prefix of a self-hosted server, so a registry hit has to
// be consulted first or it would be misclassified as GitHub Enterprise.
func TestDetectUsesRegistryBeforePrefix(t *testing.T) {
	t.Parallel()

	registry := New()

	tests := []struct {
		name string
		host string
		want Kind
	}{
		{name: "github.com is not enterprise", host: "github.com", want: KindGitHub},
		{name: "gitea.com is gitea", host: "gitea.com", want: KindGitea},
		{name: "codeberg.org is gitea", host: "codeberg.org", want: KindGitea},
		{name: "gitlab.com is gitlab", host: "gitlab.com", want: KindGitLab},
		{name: "bitbucket.org is bitbucket", host: "bitbucket.org", want: KindBitbucket},
		{
			name: "gist.github.com is github",
			host: "gist.github.com",
			want: KindGitHub,
		},
		{
			name: "google source host with a forge prefix",
			host: "gitlab.googlesource.com",
			want: KindGoogleSource,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Detect(registry, tt.host, "")
			assert.Equal(t, tt.want, got.Kind)
			assert.Equal(t, tt.host, got.Host)
		})
	}
}

// TestDetectPrefixesSelfHosted covers the subdomain heuristic.
func TestDetectPrefixesSelfHosted(t *testing.T) {
	t.Parallel()

	registry := New()

	tests := []struct {
		name string
		host string
		want Kind
	}{
		{name: "gitlab prefix", host: "gitlab.example.com", want: KindGitLab},
		{name: "gitea prefix", host: "gitea.example.com", want: KindGitea},
		{name: "forgejo prefix", host: "forgejo.example.com", want: KindGitea},
		{name: "github prefix is enterprise", host: "github.acme.io", want: KindGitHubEnterprise},
		{name: "unknown host", host: "git.example.org", want: KindUnknown},
		{name: "empty host", host: "", want: KindUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Detect(registry, tt.host, "")
			assert.Equal(t, tt.want, got.Kind)
		})
	}
}

// TestDetectUsesRealmBeforePrefix checks the server's own answer wins over a
// guess from the hostname.
//
// A known host must keep its registry kind even when the server sends a
// different realm, or a GitHub host answering with realm="GitLab" would be
// treated as GitLab.
func TestDetectUsesRealmBeforePrefix(t *testing.T) {
	t.Parallel()

	registry := New()

	tests := []struct {
		name  string
		host  string
		realm string
		want  Kind
	}{
		{name: "registry beats realm", host: "github.com", realm: "GitLab", want: KindGitHub},

		{name: "gitlab realm", host: "git.example.com", realm: "GitLab", want: KindGitLab},
		{name: "gitea realm", host: "git.example.com", realm: "Gitea", want: KindGitea},
		{name: "forgejo realm", host: "git.example.com", realm: "Forgejo", want: KindGitea},
		{name: "github realm is enterprise", host: "git.example.com", realm: "GitHub", want: KindGitHubEnterprise},
		{name: "NotGitLab is not GitLab", host: "git.example.com", realm: "NotGitLab", want: KindUnknown},

		{name: "gitea at a github name", host: "github.example.com", realm: "Gitea", want: KindGitea},
		{name: "gitlab at a github name", host: "github.example.com", realm: "GitLab", want: KindGitLab},
		{name: "gitea at a gitlab name", host: "gitlab.example.com", realm: "Gitea", want: KindGitea},
		{name: "enterprise at a gitlab name", host: "gitlab.example.com", realm: "GitHub", want: KindGitHubEnterprise},
		{name: "forgejo at a gitea name", host: "gitea.example.com", realm: "Forgejo", want: KindGitea},
		{name: "gitea at a forgejo name", host: "forgejo.example.com", realm: "Gitea", want: KindGitea},
		{name: "gitlab at a forgejo name", host: "forgejo.example.com", realm: "GitLab", want: KindGitLab},
		{name: "unknown realm leaves the prefix", host: "gitlab.example.com", realm: "SSO", want: KindGitLab},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Detect(registry, tt.host, `Basic realm="`+tt.realm+`"`)
			assert.Equal(t, tt.want, got.Kind)
		})
	}
}

// TestDetectJoinsMultipleChallenges checks every challenge is considered.
//
// A server may send a known forge realm in a later header value, and a helper
// that stopped at the first one would miss it.
func TestDetectJoinsMultipleChallenges(t *testing.T) {
	t.Parallel()

	registry := New()
	wwwAuth := `Basic realm="Unknown"` + "\n" + `Bearer realm="Gitea"`

	got := Detect(registry, "unknown.example.com", wwwAuth)
	assert.Equal(t, KindGitea, got.Kind, "a known realm wins over an earlier unknown one")
}

// TestDetectIgnoresCaseAndTheDefaultPort checks what depends on the host name.
//
// Bitbucket accepts a token only with its own username, so a missed name would
// make Git send one that Bitbucket refuses.
func TestDetectIgnoresCaseAndTheDefaultPort(t *testing.T) {
	t.Parallel()

	bitbucket := Detect(New(), "BitBucket.org:443", "")
	assert.Equal(t, Detected{Kind: KindBitbucket, Host: "bitbucket.org"}, bitbucket)
	assert.Equal(t, usernameTokenAuth, bitbucket.Kind.DefaultUsername())

	assert.Equal(
		t,
		Detected{Kind: KindGitLab, Host: "gitlab.example.com:8443"},
		Detect(New(), "GitLab.example.com:8443", ""),
	)
}

// TestDetectWithNilRegistry checks a nil registry is a miss, not a panic.
func TestDetectWithNilRegistry(t *testing.T) {
	t.Parallel()

	got := Detect(nil, "github.com", "")
	assert.Equal(t, KindGitHubEnterprise, got.Kind, "github prefix still applies")
	assert.Equal(t, "github.com", got.Host)
}

// TestDeriveRejectsHostedKinds checks derivation is limited to self-hosted
// families.
//
// A public host has no remote root to derive from, and a public client must
// come from the registry instead.
func TestDeriveRejectsHostedKinds(t *testing.T) {
	t.Parallel()

	const gitURL = "https://example.com"

	tests := []struct {
		name string
		kind Kind
	}{
		{name: "unknown", kind: KindUnknown},
		{name: "github", kind: KindGitHub},
		{name: "bitbucket", kind: KindBitbucket},
		{name: "google source", kind: KindGoogleSource},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Derive(tt.kind, gitURL)
			require.ErrorIs(t, err, errNotSelfHosted)
		})
	}
}

// TestDeriveSelfHosted pins the client of every self-hosted family.
//
// Only Gitea gets a client ID, because its servers register an application for
// this helper. An operator has to register one on the others.
func TestDeriveSelfHosted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		clientID string
		endpoint oauth2.Endpoint
		kind     Kind
	}{
		{
			name:     "gitea",
			kind:     KindGitea,
			clientID: universalGiteaClientID,
			endpoint: oauth2.Endpoint{
				AuthURL:   "https://git.example.com/login/oauth/authorize",
				TokenURL:  "https://git.example.com/login/oauth/access_token",
				AuthStyle: oauth2.AuthStyleInParams,
			},
		},
		{
			name: "gitlab",
			kind: KindGitLab,
			endpoint: oauth2.Endpoint{
				AuthURL:       "https://git.example.com/oauth/authorize",
				DeviceAuthURL: "https://git.example.com/oauth/authorize_device",
				TokenURL:      "https://git.example.com/oauth/token",
				AuthStyle:     oauth2.AuthStyleInParams,
			},
		},
		{
			name: "github enterprise",
			kind: KindGitHubEnterprise,
			endpoint: oauth2.Endpoint{
				AuthURL:       "https://git.example.com/login/oauth/authorize",
				DeviceAuthURL: "https://git.example.com/login/device/code",
				TokenURL:      "https://git.example.com/login/oauth/access_token",
				AuthStyle:     oauth2.AuthStyleInParams,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := Derive(tt.kind, "https://git.example.com")
			require.NoError(t, err)

			assert.Equal(t, "git.example.com", client.Host)
			assert.Equal(t, tt.endpoint, client.Endpoint)
			assert.Equal(t, tt.clientID, client.ClientID)
			assert.Empty(t, client.ClientSecret, "this program carries no secret")
			assert.Equal(t, tt.kind.profile().scopes, client.Scopes)
			assert.True(t, client.PKCE, "PKCE is mandatory for a public client")
		})
	}
}

// TestDeriveRejectsMalformedURL checks a bad remote root is an error, not a
// process exit.
//
// This runs during a git operation, so it has to return rather than take the
// process down.
func TestDeriveRejectsMalformedURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		gitURL string
	}{
		{name: "empty", gitURL: ""},
		{name: "no scheme", gitURL: "git.example.com"},
		{name: "no host", gitURL: "https://"},
		{name: "relative", gitURL: "/repo.git"},
		{name: "scp-like", gitURL: "git@example.com:repo.git"},
		{name: "cleartext", gitURL: "http://git.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Derive(KindGitea, tt.gitURL)
			require.Error(t, err)
		})
	}
}

// TestDeriveTrimsTrailingSlash checks the joined path has no double slash.
func TestDeriveTrimsTrailingSlash(t *testing.T) {
	t.Parallel()

	for _, gitURL := range []string{"https://git.example.com/", "https://git.example.com//"} {
		client, err := Derive(KindGitea, gitURL)
		require.NoError(t, err)

		assert.Equal(t, "https://git.example.com/login/oauth/authorize", client.Endpoint.AuthURL, "git URL %q", gitURL)
		assert.Equal(t, "git.example.com", client.Host, "git URL %q", gitURL)
	}
}

// TestDeriveKeepsPortInHost checks a non-default port is preserved.
func TestDeriveKeepsPortInHost(t *testing.T) {
	t.Parallel()

	client, err := Derive(KindGitea, "https://git.example.com:8443")
	require.NoError(t, err)

	assert.Equal(t, "git.example.com:8443", client.Host)
}
