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
