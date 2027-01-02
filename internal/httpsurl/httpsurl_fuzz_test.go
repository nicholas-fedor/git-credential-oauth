// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpsurl

import (
	"errors"
	"testing"
)

// FuzzParse checks an accepted address is always https with a host name.
//
// The seeds cover plain addresses, a host that is only a port or a user, other
// schemes, and broken escapes. Every refusal must be one of the exported errors.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"https://git.example.com:8443/oauth/token?a=b#c",
		"HTTPS://user:pass@[::1]:443",
		"https://:443/token",
		"https://user@/token",
		"https:token",
		"http://git.example.com",
		"//git.example.com",
		"https://git.example.com/%zz",
		"",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, rawURL string) {
		parsed, err := Parse(rawURL)
		if err != nil {
			if parsed != nil || !isRefusal(err) {
				t.Fatalf("Parse(%q) = %v, %v", rawURL, parsed, err)
			}

			return
		}

		if parsed.Scheme != "https" || parsed.Hostname() == "" {
			t.Fatalf("Parse(%q) accepted scheme %q and host %q", rawURL, parsed.Scheme, parsed.Host)
		}
	})
}

// isRefusal reports whether err is one of the errors that Parse documents.
func isRefusal(err error) bool {
	return errors.Is(err, ErrParse) || errors.Is(err, ErrMalformed) || errors.Is(err, ErrInsecure)
}
