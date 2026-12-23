// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

// unopenableURL holds a NUL, which Windows cannot accept in a string.
//
// It keeps these tests from opening a real browser, even when the check they
// cover is broken.
const unopenableURL = "https://example.com/\x00"

// TestLaunchRejectsNUL checks a URL Windows would cut short is refused.
func TestLaunchRejectsNUL(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, launch(t.Context(), unopenableURL), syscall.EINVAL)
}

// TestLaunchStopsWhenCanceled checks a canceled request opens nothing.
func TestLaunchStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, launch(ctx, unopenableURL), context.Canceled)
}
