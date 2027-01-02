// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package credential

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestScopedConfigKey checks the URL goes between the section and the name.
//
// Git matches the URL against the remote, so a key without the port would never
// match a remote that has one.
func TestScopedConfigKey(t *testing.T) {
	t.Parallel()

	assert.Equal(
		t,
		"credential.https://git.example.com:8443.oauthTokenURL",
		ScopedConfigKey(ConfigTokenURL, "https://git.example.com:8443"),
	)
}
