// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package browser

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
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

	require.ErrorIs(t, launch("https://example.com"), ErrNoBrowser)
}

// TestLaunchReportsFailedCommand checks a failure is not a missing command.
func TestLaunchReportsFailedCommand(t *testing.T) {
	stubCommand(t, "exit 3")

	err := launch("https://example.com")
	require.ErrorContains(t, err, "exit status 3")
	assert.NotErrorIs(t, err, ErrNoBrowser)
}

// TestOpenLeavesTheCommandRunning checks that the end of a request does not close
// the browser.
//
// The command must also lead its own session. Ctrl-C in the terminal would otherwise
// end it with the helper, and a command that reads the terminal could hang.
func TestOpenLeavesTheCommandRunning(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STUB_DIR", dir)
	stubCommand(t, `echo $$ > "$STUB_DIR/pid.tmp"
/bin/mv "$STUB_DIR/pid.tmp" "$STUB_DIR/pid"
while [ ! -e "$STUB_DIR/release" ]; do /bin/sleep 0.01; done
: > "$STUB_DIR/finished"`)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	release := func() error {
		return os.WriteFile(filepath.Join(dir, "release"), nil, 0o600)
	}

	done := make(chan error, 1)
	exited := make(chan struct{})
	opener := &Opener{launch: func(targetURL string) error {
		defer close(exited)

		return launch(targetURL)
	}}

	// A failed check must not leave the command waiting for its release.
	t.Cleanup(func() {
		assert.NoError(t, release())
		<-exited
	})

	go func() { done <- opener.Open(ctx, "https://example.com") }()

	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(dir, "pid"))

		return err == nil
	}, 5*time.Second, 5*time.Millisecond)

	text, err := os.ReadFile(filepath.Join(dir, "pid"))
	require.NoError(t, err)

	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	require.NoError(t, err)

	session, err := unix.Getsid(pid)
	require.NoError(t, err)
	assert.Equal(t, pid, session)

	cancel()
	require.ErrorIs(t, <-done, context.Canceled)

	require.NoError(t, release())
	<-exited
	assert.FileExists(t, filepath.Join(dir, "finished"))
}
