// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// unopenableURL holds a NUL, which Windows cannot accept in a string.
	//
	// It keeps the tests that use it from opening a real browser, even when the
	// check they cover is broken.
	unopenableURL = "https://example.com/\x00"

	// stubBrowserArg is the first argument that makes this test program act as a
	// browser.
	stubBrowserArg = "stub-browser"

	// launchTimeout bounds the wait for Windows to start a program.
	launchTimeout = 20 * time.Second
)

// TestMain runs the tests, or acts as the browser that Windows starts.
//
// A registered browser command names the stub argument, a file, and the URL.
// The stub writes every argument after the file name to the file, one per line.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == stubBrowserArg {
		received := strings.Join(os.Args[3:], "\n")

		err := os.WriteFile(os.Args[2], []byte(received), 0o600)
		if err != nil {
			panic(err)
		}

		return
	}

	m.Run()
}

// registerStubBrowser makes this test program the browser for a new URL scheme.
//
// The scheme has a random name and is registered for the current user only. It
// is removed when the test ends.
//
// See https://learn.microsoft.com/previous-versions/windows/internet-explorer/ie-developer/platform-apis/aa767914(v=vs.85).
//
// Parameters:
//   - t: test that owns the scheme.
//   - urlParameter: %1, which Windows replaces with the URL. It may have quotes
//     around it.
//
// Returns:
//   - scheme: URL scheme that opens the stub browser.
//   - output: file where the stub browser writes the arguments it received.
func registerStubBrowser(t *testing.T, urlParameter string) (scheme, output string) {
	t.Helper()

	program, err := os.Executable()
	require.NoError(t, err)

	output = filepath.Join(t.TempDir(), "arguments")
	scheme = "gco-test-" + strings.ToLower(rand.Text()[:16])

	root := `Software\Classes\` + scheme
	command := root + `\shell\open\command`

	t.Cleanup(func() {
		// Windows deletes only a key that has no subkeys.
		for _, path := range []string{command, root + `\shell\open`, root + `\shell`, root} {
			assert.NoError(t, registry.DeleteKey(registry.CURRENT_USER, path))
		}
	})

	setRegistryValue(t, root, "", "URL:"+scheme)
	setRegistryValue(t, root, "URL Protocol", "")
	setRegistryValue(t, command, "",
		windows.ComposeCommandLine([]string{program, stubBrowserArg, output})+" "+urlParameter)

	return scheme, output
}

// setRegistryValue writes a string value for the current user.
//
// Parameters:
//   - t: test that needs the value.
//   - path: key that holds the value. It is created when it does not exist.
//   - name: value name. Empty names the default value.
//   - data: string to write.
func setRegistryValue(t *testing.T, path, name, data string) {
	t.Helper()

	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	require.NoError(t, err)

	defer func() { assert.NoError(t, key.Close()) }()

	require.NoError(t, key.SetStringValue(name, data))
}

// TestOpenPassesWholeURL checks a browser receives the whole URL as one argument.
//
// Browsers register their command with or without quotes around the URL, so
// both forms are covered. A temporary scheme replaces https just before the
// launch, so no real browser opens.
func TestOpenPassesWholeURL(t *testing.T) {
	t.Parallel()

	const (
		// valid holds every punctuation character a URL allows.
		valid = "://example.com/a;b,c(d)'e'*!$@:?scope=repo+gist&q=[1]" +
			"&redirect_uri=http%3A%2F%2F127.0.0.1%3A4321&code_challenge=x-_Y~#top"

		// injected tries to add an argument and a command.
		injected = `" --flag="x&calc.exe&%USERNAME%^|<x>\`

		// encoded is the injected text as the browser must receive it.
		encoded = "%22%20--flag=%22x&calc.exe&%25USERNAME%25%5E%7C%3Cx%3E%5C"
	)

	tests := map[string]string{
		"quoted":   `"%1"`,
		"unquoted": `%1`,
	}

	for name, urlParameter := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), launchTimeout)
			defer cancel()

			scheme, output := registerStubBrowser(t, urlParameter)

			opener := &Opener{launch: func(ctx context.Context, targetURL string) error {
				return launch(ctx, scheme+strings.TrimPrefix(targetURL, schemeHTTPS))
			}}

			require.NoError(t, opener.Open(ctx, schemeHTTPS+valid+injected))

			var received []byte

			// Windows does not wait for the browser, so wait for its output.
			require.EventuallyWithT(t, func(collect *assert.CollectT) {
				var err error

				received, err = os.ReadFile(output)
				require.NoError(collect, err)
				require.NotEmpty(collect, received)
			}, launchTimeout, 50*time.Millisecond)
			assert.Equal(t, scheme+valid+encoded, string(received))
		})
	}
}

// TestLaunchReportsFailure checks the caller learns Windows opened nothing.
func TestLaunchReportsFailure(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), launchTimeout)
	defer cancel()

	missing := filepath.Join(t.TempDir(), "missing")

	require.ErrorContains(t, launch(ctx, missing), "ShellExecuteW")
}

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
