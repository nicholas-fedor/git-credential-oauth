// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package browser

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubCommand makes a shell script the only command on PATH.
//
// The script takes the name of the platform's opener command, so no test starts
// a real browser.
//
// Parameters:
//   - t: test that owns the script and the PATH change.
//   - body: shell commands to run.
func stubCommand(t *testing.T, body string) {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, commandName(runtime.GOOS))

	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700))
	t.Setenv("PATH", dir)
}

// TestCommandName covers the command for each platform.
func TestCommandName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "open", commandName("darwin"))
	assert.Equal(t, "xdg-open", commandName("linux"))
	assert.Equal(t, "xdg-open", commandName("freebsd"))
}

// TestOpenRunsPlatformCommand checks the default launcher passes one argument.
//
// The URL holds shell operators, which must reach the command as plain text.
func TestOpenRunsPlatformCommand(t *testing.T) {
	const target = "https://example.com/a?x=1&touch+injected;$(id)"

	output := filepath.Join(t.TempDir(), "args")
	t.Setenv("STUB_OUTPUT", output)
	stubCommand(t, `printf '%s\n' "$#" "$@" > "$STUB_OUTPUT"`)

	opener := &Opener{launch: nil}
	require.NoError(t, opener.Open(t.Context(), target))

	got, err := os.ReadFile(output)
	require.NoError(t, err)
	assert.Equal(t, "1\n"+target+"\n", string(got))
}

// TestLaunchReportsMissingCommand checks a headless host gets its own error.
func TestLaunchReportsMissingCommand(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	require.ErrorIs(t, launch(t.Context(), "https://example.com"), ErrNoBrowser)
}

// TestLaunchReportsFailedCommand checks a failure is not a missing command.
func TestLaunchReportsFailedCommand(t *testing.T) {
	stubCommand(t, "exit 3")

	err := launch(t.Context(), "https://example.com")
	require.ErrorContains(t, err, "exit status 3")
	assert.NotErrorIs(t, err, ErrNoBrowser)
}

// TestLaunchStopsWhenCanceled checks a canceled request opens nothing.
func TestLaunchStopsWhenCanceled(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("STUB_OUTPUT", started)
	stubCommand(t, `: > "$STUB_OUTPUT"`)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, launch(ctx, "https://example.com"), context.Canceled)
	assert.NoFileExists(t, started)
}

// TestLaunchReportsCancellationWhileRunning checks a command killed by a
// canceled request is reported as canceled, not as a failed command.
func TestLaunchReportsCancellationWhileRunning(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("STUB_OUTPUT", started)
	stubCommand(t, `: > "$STUB_OUTPUT"; exec /bin/sleep 10`)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)

	go func() { done <- launch(ctx, "https://example.com") }()

	require.Eventually(t, func() bool {
		_, err := os.Stat(started)

		return err == nil
	}, 5*time.Second, 5*time.Millisecond)
	cancel()

	require.ErrorIs(t, <-done, context.Canceled)
}
