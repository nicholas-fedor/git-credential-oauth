// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FuzzOpen checks every URL that reaches the operating system is safe to pass on.
//
// The seeds cover a normal sign-in URL, characters that split a Windows command
// line, broken percent-encoding, and targets that are not https. A launched URL
// must be https with a host, hold no character that can end an argument, and
// stay the same when it is encoded again.
func FuzzOpen(f *testing.F) {
	for _, seed := range []string{
		"https://github.com/login/oauth/authorize?client_id=abc&state=s%2Fs",
		`https://evil.example/a?q=" --flag="x\`,
		"https://evil.example/a?q=%USERNAME%&%4",
		"HTTPS://bücher.example/é",
		"file:///etc/passwd",
		`C:\Windows\System32\calc.exe`,
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, target string) {
		opener, launched := recordingOpener()

		err := opener.Open(t.Context(), target)
		if err != nil {
			require.ErrorIs(t, err, errUnsafeURL)
			assert.Empty(t, *launched)

			return
		}

		require.Len(t, *launched, 1)
		got := (*launched)[0]

		parsed, err := url.Parse(got)
		require.NoError(t, err)
		assert.Equal(t, "https", parsed.Scheme)
		assert.NotEmpty(t, parsed.Hostname())
		assert.False(t, strings.ContainsAny(got, "\"\\ |<>^`\x00\r\n\t"), "got %q", got)
		assert.Equal(t, got, escapeURL(got))
	})
}
