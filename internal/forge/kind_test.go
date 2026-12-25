// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wantProfile records the expected facts for one family.
//
// The table is written out rather than derived from the code, so a family that
// changes behavior fails this test instead of silently changing with it.
type wantProfile struct {
	loginHint    string
	username     string
	clientID     string
	scopes       []string
	kind         Kind
	selfHosted   bool
	registration setupHint
	bearer       bool
	secret       secretUse
}

// allKinds is the authoritative list of families.
var allKinds = []Kind{
	KindUnknown,
	KindGitHub,
	KindGitHubEnterprise,
	KindGitLab,
	KindGitea,
	KindBitbucket,
	KindGoogleSource,
}

// TestKindProfileTableCoversEveryFamily checks the table is exhaustive.
//
// Adding a family means adding a constant and a profile entry. A missing entry
// would fall back to the zero profile and quietly behave like KindUnknown, so
// this test fails when the two lists drift apart.
func TestKindProfileTableCoversEveryFamily(t *testing.T) {
	t.Parallel()

	assert.Len(t, allKinds, kindCount, "every kind is covered by this test")
	assert.Len(t, kindProfiles, kindCount, "table is sized to every kind")

	for kind := KindUnknown; int(kind) < kindCount; kind++ {
		assert.Contains(t, allKinds, kind, "kind %s is covered", kind)
	}
}

// TestKindProfileFacts pins each family's recorded behavior.
func TestKindProfileFacts(t *testing.T) {
	t.Parallel()

	want := []wantProfile{
		{
			kind:         KindUnknown,
			username:     "oauth2",
			loginHint:    "",
			registration: setupRegister,
		},
		{
			kind:         KindGitHub,
			username:     "oauth2",
			loginHint:    loginParamGitHub,
			scopes:       []string{"repo", "gist", "workflow"},
			registration: setupGitHub,
			secret:       secretRequired,
		},
		{
			kind:         KindGitHubEnterprise,
			username:     "oauth2",
			loginHint:    loginParamGitHub,
			scopes:       []string{"repo", "gist", "workflow"},
			registration: setupGitHubEnterprise,
			selfHosted:   true,
			secret:       secretRequired,
		},
		{
			kind:         KindGitLab,
			username:     "oauth2",
			scopes:       []string{"read_repository", "write_repository"},
			registration: setupGitLab,
			selfHosted:   true,
		},
		{
			kind:       KindGitea,
			username:   "oauth2",
			clientID:   "a4792ccc-144e-407e-86c9-5e7d8d9c3269",
			scopes:     []string{"read:repository", "write:repository"},
			bearer:     true,
			selfHosted: true,
		},
		{
			kind:         KindBitbucket,
			username:     "x-token-auth",
			scopes:       []string{"repository", "repository:write"},
			registration: setupBitbucket,
			bearer:       true,
			secret:       secretRequired,
		},
		{
			kind:         KindGoogleSource,
			username:     "oauth2",
			scopes:       []string{"https://www.googleapis.com/auth/gerritcodereview"},
			loginHint:    loginParamGoogle,
			registration: setupGoogle,
			bearer:       true,
			secret:       secretOptional,
		},
	}

	require.Len(t, want, len(allKinds))

	for _, expected := range want {
		t.Run(expected.kind.String(), func(t *testing.T) {
			t.Parallel()

			profile := expected.kind.profile()

			assert.Equal(t, expected.selfHosted, expected.kind.IsSelfHosted(), "self-hosted")
			assert.Equal(t, expected.scopes, profile.scopes, "scopes")
			assert.Equal(t, expected.registration, profile.setup, "setup guidance")
			assert.Equal(t, expected.bearer, expected.kind.SupportsBearerToken(), "bearer")
			assert.Equal(t, expected.clientID, profile.clientID, "server-registered client ID")
			assert.Equal(t, expected.loginHint, expected.kind.LoginHintParam(), "login hint")
			assert.Equal(t, expected.username, expected.kind.DefaultUsername(), "username")
			assert.Equal(t, expected.secret, profile.secret, "client secret")
		})
	}
}

// TestSetupHintSaysWhereToRegisterAndWhatToSet pins every family's guidance.
//
// This program ships no application, so the hint is how a first-time user
// learns to register one. It is written out in full for each family because a
// wrong form path or a missing key leaves them with nothing else to go on.
func TestSetupHintSaysWhereToRegisterAndWhatToSet(t *testing.T) {
	t.Parallel()

	const (
		host   = "git.example.com"
		gitURL = "https://git.example.com"

		clientKey = "credential.https://git.example.com.oauthClientId"
		secretKey = "credential.https://git.example.com.oauthClientSecret"
		urlKeys   = "credential.https://git.example.com.oauthAuthURL, and " +
			"credential.https://git.example.com.oauthTokenURL"

		generic = "Register an OAuth application on this host with redirect URI " +
			"http://127.0.0.1."
		idAndSecret = " Then set Git config keys " + clientKey + " and " + secretKey + "."
	)

	want := map[Kind]string{
		KindUnknown: generic + " Then set Git config key " + clientKey + ".",
		KindGitHub: "Register an OAuth application at " +
			"https://github.com/settings/applications/new with callback URL " +
			"http://127.0.0.1." + idAndSecret,
		KindGitHubEnterprise: "Register an OAuth application at " +
			"https://git.example.com/settings/applications/new with callback URL " +
			"http://127.0.0.1." + idAndSecret,
		KindGitLab: "Register an OAuth application at " +
			"https://git.example.com/-/user_settings/applications with redirect URI " +
			"http://127.0.0.1, Confidential cleared, and the read_repository and " +
			"write_repository scopes. Then set Git config key " + clientKey + ".",
		KindGitea: generic + " Then set Git config keys " + clientKey + ", " +
			urlKeys + ".",
		KindBitbucket: "Add an OAuth consumer under your Bitbucket workspace " +
			"settings with callback URL http://127.0.0.1 and repository read and " +
			"write permissions." + idAndSecret,
		KindGoogleSource: "Create an OAuth client ID of type Desktop app at " +
			"https://console.developers.google.com/auth/clients." + idAndSecret,
	}

	require.Len(t, want, len(allKinds), "every family has pinned guidance")

	for _, kind := range allKinds {
		detected := Detected{Host: host, Kind: kind}

		assert.Equal(t, want[kind], detected.SetupHint(gitURL), "kind %s", kind)
	}
}

// TestSetupHintNamesNoOtherProject checks the guidance stands on its own.
//
// A hint that linked to another project's issue tracker would send this
// program's users there for support.
func TestSetupHintNamesNoOtherProject(t *testing.T) {
	t.Parallel()

	for _, kind := range allKinds {
		detected := Detected{Host: "git.example.com", Kind: kind}
		hint := detected.SetupHint("https://git.example.com")

		assert.NotContains(t, hint, "/issues/", "kind %s", kind)
	}
}

// TestSecretFamiliesNameTheSecretKey checks the key hint follows the profile.
//
// The hint names the secret even where the forge calls it optional, because the
// application comes with one.
func TestSecretFamiliesNameTheSecretKey(t *testing.T) {
	t.Parallel()

	const gitURL = "https://git.example.com"

	for _, kind := range allKinds {
		detected := Detected{Host: "git.example.com", Kind: kind}
		hint := detected.ConfigKeyHint(gitURL)

		assert.Contains(t, hint, "oauthClientId", "kind %s", kind)

		if kind.profile().secret != secretNone {
			assert.Contains(t, hint, "oauthClientSecret", "kind %s", kind)
		} else {
			assert.NotContains(t, hint, "oauthClientSecret", "kind %s", kind)
		}
	}
}

// TestUndeclaredKindBehavesAsUnknown checks the table bounds.
//
// An out-of-range kind must degrade rather than panic, so a bad value read
// from configuration cannot crash a credential request.
func TestUndeclaredKindBehavesAsUnknown(t *testing.T) {
	t.Parallel()

	unknown := KindUnknown.profile()

	for _, kind := range []Kind{Kind(-1), Kind(kindCount), Kind(kindCount + 10)} {
		assert.Equal(t, unknown, kind.profile(), "kind %s", kind)
		assert.False(t, kind.IsSelfHosted())
		assert.False(t, kind.SupportsBearerToken())
		assert.Empty(t, kind.LoginHintParam())
		assert.NotEmpty(t, kind.String(), "an undeclared kind still names itself")

		_, err := Derive(kind, "https://git.example.com")
		require.ErrorIs(t, err, errNotSelfHosted)
	}
}

// TestRootOfNeedsAnAuthorizationPath covers a family without one. Every address
// ends with an empty path, so the whole address must not be taken for a root.
func TestRootOfNeedsAnAuthorizationPath(t *testing.T) {
	t.Parallel()

	root, usual := KindUnknown.profile().paths.rootOf("https://git.example.com/oauth/authorize")
	assert.False(t, usual)
	assert.Empty(t, root)
}

// TestKindIsNeverEmpty checks the zero value is a real classification.
func TestKindIsNeverEmpty(t *testing.T) {
	t.Parallel()

	assert.Equal(t, KindUnknown, Kind(0))
	assert.True(t, slices.Contains(allKinds, Kind(0)))
}
