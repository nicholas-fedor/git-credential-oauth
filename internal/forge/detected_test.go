// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestConfigKeyHintForEveryShape pins the three sentence shapes.
func TestConfigKeyHintForEveryShape(t *testing.T) {
	t.Parallel()

	const gitURL = "https://git.example.com"

	tests := []struct {
		want string
		kind Kind
	}{
		{
			kind: KindGitLab,
			want: "Set Git config key credential.https://git.example.com.oauthClientId.",
		},
		{
			kind: KindBitbucket,
			want: "Set Git config keys credential.https://git.example.com.oauthClientId" +
				" and credential.https://git.example.com.oauthClientSecret.",
		},
		{
			kind: KindGitea,
			want: "Set Git config keys credential.https://git.example.com.oauthClientId," +
				" credential.https://git.example.com.oauthAuthURL," +
				" and credential.https://git.example.com.oauthTokenURL.",
		},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, Detected{Kind: tt.kind}.ConfigKeyHint(gitURL), "kind %s", tt.kind)
	}
}

// TestSecretHintNamesOnlyTheSecretKey checks the hint leaves out the client ID,
// which is already set when the secret is found missing.
func TestSecretHintNamesOnlyTheSecretKey(t *testing.T) {
	t.Parallel()

	hint := SecretHint("https://github.com")

	assert.Contains(t, hint, "Set Git config key credential.https://github.com.oauthClientSecret.")
	assert.NotContains(t, hint, keyOAuthClientID)
}

// TestCredentialKeyKeepsThePortAndPath checks the key matches what Git looks up.
//
// Git matches credential.<url>.* keys against the remote, so a key built
// without the port would never match a remote that has one.
func TestCredentialKeyKeepsThePortAndPath(t *testing.T) {
	t.Parallel()

	assert.Equal(t,
		"credential.https://git.example.com:8443.oauthClientId",
		credentialKey("https://git.example.com:8443", "oauthClientId"))
}

// TestRegistrationHintUsesTheRequestedEnterpriseHost checks the form address.
//
// A GitHub Enterprise application is registered on the instance itself, so
// the hint must not send the operator to github.com.
func TestRegistrationHintUsesTheRequestedEnterpriseHost(t *testing.T) {
	t.Parallel()

	hint := Detected{Host: "github.example.com", Kind: KindGitHubEnterprise}.registrationHint()

	assert.Contains(t, hint, "https://github.example.com/settings/applications/new")
	assert.NotContains(t, hint, "https://github.com/")
}
