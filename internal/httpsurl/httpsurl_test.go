// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpsurl

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParse covers each reason to refuse an address.
//
// The scheme decides whether a token is sent in the open, so nothing but https
// is accepted.
func TestParse(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		want   error
		rawURL string
		host   string
	}{
		"host":                {rawURL: "https://git.example.com", host: "git.example.com"},
		"port and path":       {rawURL: "https://git.example.com:8443/a/b.git", host: "git.example.com:8443"},
		"uppercase scheme":    {rawURL: "HTTPS://git.example.com", host: "git.example.com"},
		"IPv6 address":        {rawURL: "https://[2001:db8::1]:8443", host: "[2001:db8::1]:8443"},
		"http":                {rawURL: "http://git.example.com", want: ErrInsecure},
		"uppercase http":      {rawURL: "HTTP://git.example.com", want: ErrInsecure},
		"other scheme":        {rawURL: "ftp://git.example.com", want: ErrInsecure},
		"empty":               {rawURL: "", want: ErrMalformed},
		"no scheme":           {rawURL: "git.example.com", want: ErrMalformed},
		"path":                {rawURL: "/path", want: ErrMalformed},
		"no host":             {rawURL: "https:///path", want: ErrMalformed},
		"no slashes":          {rawURL: "https:token", want: ErrMalformed},
		"port without a host": {rawURL: "https://:443/path", want: ErrMalformed},
		"user without a host": {rawURL: "https://user@/path", want: ErrMalformed},
		"script":              {rawURL: "javascript:alert(1)", want: ErrMalformed},
		"no scheme name":      {rawURL: "://bad", want: ErrParse},
		"bad escape":          {rawURL: "https://git.example.com/%zz", want: ErrParse},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			parsed, err := Parse(tt.rawURL)
			require.ErrorIs(t, err, tt.want)

			if tt.want == nil {
				assert.Equal(t, tt.host, parsed.Host)
			}
		})
	}
}

// TestSameHost covers case and the default port.
func TestSameHost(t *testing.T) {
	t.Parallel()

	assert.True(t, SameHost("git.example.com", "GIT.example.com"))
	assert.True(t, SameHost("git.example.com:443", "git.example.com"))
	assert.True(t, SameHost("[::1]", "[::1]:443"))
	assert.False(t, SameHost("git.example.com:8443", "git.example.com"))
	assert.False(t, SameHost("git.example.com", "codeberg.org"))
	assert.False(t, SameHost("", "git.example.com"))
}
