// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/git-credential-oauth/internal/oauth"
)

// TestCallbackFactoryPassesTheStateOn checks the server waits for the state that
// the grant gave the adapter.
func TestCallbackFactoryPassesTheStateOn(t *testing.T) {
	t.Parallel()

	server, err := newCallbackFactory().Start(t.Context(), "", "state-1")
	require.NoError(t, err)

	t.Cleanup(func() { _ = server.Close() })

	assert.True(t, strings.HasPrefix(server.RedirectURL(), "http://127.0.0.1:"))

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, server.RedirectURL()+"/?state=state-1", http.NoBody,
	)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestCallbackFactorySatisfiesInterface is a compile-time style check.
func TestCallbackFactorySatisfiesInterface(t *testing.T) {
	t.Parallel()

	var factory oauth.CallbackFactory = newCallbackFactory()
	assert.NotNil(t, factory)
}

// TestCallbackFactoryCloseIsIdempotent checks the server closes cleanly once.
//
// The authorization-code grant closes the callback on every path, including
// error paths, so a second close must not panic.
func TestCallbackFactoryCloseIsIdempotent(t *testing.T) {
	t.Parallel()

	server, err := newCallbackFactory().Start(t.Context(), "", "state-1")
	require.NoError(t, err)
	require.NotNil(t, server)

	require.NoError(t, server.Close())
	assert.NotPanics(t, func() {
		_ = server.Close()
	})
}

// TestNewCallbackFactoryUsesVersion checks the pages carry the build
// version, which is what a user reports when something goes wrong.
func TestNewCallbackFactoryUsesVersion(t *testing.T) {
	t.Parallel()

	factory := newCallbackFactory()
	require.NotNil(t, factory.inner)

	concrete := factory.inner
	assert.NotEmpty(t, concrete.Version)
}

// TestCallbackFactoryStartReturnsANilInterfaceOnFailure checks a failed start
// is visible.
//
// Returning a typed nil server inside the interface would compare unequal to
// nil, and the grant would call methods on it.
func TestCallbackFactoryStartReturnsANilInterfaceOnFailure(t *testing.T) {
	t.Parallel()

	server, err := newCallbackFactory().Start(t.Context(), "/no-host", "state-1")
	require.ErrorIs(t, err, errStartCallback)
	assert.Nil(t, server)
}
