// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSecretHintNamesOnlyTheSecretKey checks the hint leaves out the client ID,
// which is already set when the secret is found missing.
func TestSecretHintNamesOnlyTheSecretKey(t *testing.T) {
	t.Parallel()

	hint := SecretHint("https://github.com")

	assert.Contains(t, hint, "Set Git config key credential.https://github.com.oauthClientSecret.")
	assert.NotContains(t, hint, "oauthClientId")
}

// TestRegistrationHintUsesTheRequestedEnterpriseHost checks the form address.
//
// A GitHub Enterprise application is registered on the instance itself, so
// the hint must not send the operator to github.com.
func TestRegistrationHintUsesTheRequestedEnterpriseHost(t *testing.T) {
	t.Parallel()

	hint := Detected{Host: "github.example.com", Kind: KindGitHubEnterprise}.RegistrationHint()

	assert.Contains(t, hint, "https://github.example.com/settings/applications/new")
	assert.NotContains(t, hint, "https://github.com/")
}
