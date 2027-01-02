// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingOpener returns an opener that records URLs instead of opening them.
//
// Returns:
//   - *Opener: opener with a stubbed launcher.
//   - *[]string: every URL the launcher received, in order.
func recordingOpener() (*Opener, *[]string) {
	launched := &[]string{}

	return &Opener{
		launch: func(targetURL string) error {
			*launched = append(*launched, targetURL)

			return nil
		},
	}, launched
}

// TestOpenLaunchesValidURLUnchanged checks a normal sign-in URL is not altered.
//
// Encoding a character twice would change the redirect URI or the scopes, and
// the forge would refuse the request.
func TestOpenLaunchesValidURLUnchanged(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"authorization request": "https://github.com/login/oauth/authorize" +
			"?client_id=abc&code_challenge=x-_Y&redirect_uri=http%3A%2F%2F127.0.0.1%3A4321" +
			"&scope=repo+gist&state=s%2Fs",
		"port and IPv6 host":  "https://[2001:db8::1]:8443/authorize?x=1",
		"reserved characters": "https://example.com/a;b,c(d)'e'*!$@:?q=[1]#top",
	}

	for name, target := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opener, launched := recordingOpener()

			require.NoError(t, opener.Open(t.Context(), target))
			assert.Equal(t, []string{target}, *launched)
		})
	}
}

// TestOpenEncodesUnsafeCharacters checks a server cannot add browser arguments.
func TestOpenEncodesUnsafeCharacters(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		target string
		want   string
	}{
		"quoted argument": {
			target: `https://evil.example/a?q=" --flag="x`,
			want:   `https://evil.example/a?q=%22%20--flag=%22x`,
		},
		"trailing backslash": {
			target: `https://evil.example/a?q=\`,
			want:   `https://evil.example/a?q=%5C`,
		},
		"shell operators": {
			target: "https://evil.example/a?q=1|calc.exe^<x>`y`",
			want:   "https://evil.example/a?q=1%7Ccalc.exe%5E%3Cx%3E%60y%60",
		},
		"environment variable": {
			target: `https://evil.example/a?q=%USERNAME%`,
			want:   `https://evil.example/a?q=%25USERNAME%25`,
		},
		"control character": {
			target: "https://evil.example/a\n",
			want:   "https://evil.example/a%0A",
		},
		"character outside ASCII": {
			target: `https://evil.example/a?q=é`,
			want:   `https://evil.example/a?q=%C3%A9`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opener, launched := recordingOpener()

			require.NoError(t, opener.Open(t.Context(), tt.target))
			assert.Equal(t, []string{tt.want}, *launched)
		})
	}
}

// TestOpenRejectsAnythingButHTTPS checks no other target reaches the launcher.
func TestOpenRejectsAnythingButHTTPS(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"empty":             "",
		"http":              "http://example.com/authorize",
		"file":              "file:///etc/passwd",
		"custom scheme":     "ms-settings:network",
		"script":            "javascript:alert(1)",
		"unix path":         "/usr/bin/env",
		"windows path":      `C:\Windows\System32\calc.exe`,
		"network path":      `\\evil.example\share\run.exe`,
		"option":            "--version",
		"no host":           "https:///authorize",
		"port without host": "https://:443/authorize",
		"leading space":     " https://example.com/authorize",
		"quote in the host": `https://evil"x.example/authorize`,
	}

	for name, target := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opener, launched := recordingOpener()

			require.ErrorIs(t, opener.Open(t.Context(), target), errUnsafeURL)
			assert.Empty(t, *launched)
		})
	}
}

// TestOpenReturnsLaunchFailure checks the caller learns the browser did not open.
func TestOpenReturnsLaunchFailure(t *testing.T) {
	t.Parallel()

	opener := &Opener{
		launch: func(string) error { return assert.AnError },
	}

	require.ErrorIs(t, opener.Open(t.Context(), "https://example.com"), assert.AnError)
}

// TestOpenStopsWhenCanceled checks a canceled request opens nothing.
func TestOpenStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	opener, launched := recordingOpener()

	require.ErrorIs(t, opener.Open(ctx, "https://example.com"), context.Canceled)
	assert.Empty(t, *launched)
}

// TestOpenReturnsWhenCanceledDuringTheLaunch checks that a browser that stays open
// does not hold a canceled request.
func TestOpenReturnsWhenCanceledDuringTheLaunch(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		opener := &Opener{launch: func(string) error {
			time.Sleep(time.Hour)

			return nil
		}}

		require.ErrorIs(t, opener.Open(ctx, "https://example.com"), context.DeadlineExceeded)

		// Let the launch end before the test does.
		time.Sleep(time.Hour)
	})
}
