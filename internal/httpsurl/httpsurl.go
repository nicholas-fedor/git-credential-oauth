// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpsurl

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	// Scheme is the only URL scheme that an address may use.
	Scheme = "https"

	// defaultPortSuffix ends a host that spells out the default https port.
	defaultPortSuffix = ":443"
)

var (
	// ErrParse wraps a URL parse failure.
	ErrParse = errors.New("parse URL")

	// ErrMalformed is returned when a URL has no scheme or no host name.
	ErrMalformed = errors.New("URL is malformed")

	// ErrInsecure is returned when a URL is not https.
	ErrInsecure = errors.New("URL must use https")
)

// Parse parses an absolute https URL.
//
// A port alone is not a host. The error holds the URL, so a caller that must not
// show it has to replace the error.
//
// Parameters:
//   - rawURL: URL to parse.
//
// Returns:
//   - *[url.URL]: parsed URL with a host name.
//   - error: [ErrParse], [ErrMalformed], or [ErrInsecure].
func Parse(rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrParse, err)
	}

	if parsed.Scheme == "" || parsed.Hostname() == "" {
		return nil, fmt.Errorf("%w: %q", ErrMalformed, rawURL)
	}

	if parsed.Scheme != Scheme {
		return nil, fmt.Errorf("%w: %q uses %q", ErrInsecure, rawURL, parsed.Scheme)
	}

	return parsed, nil
}

// SameHost reports whether two hosts name the same https server.
//
// Case is ignored, and a host with no port matches the same host on port 443.
//
// Parameters:
//   - first: hostname, including a port when present.
//   - second: hostname, including a port when present.
//
// Returns:
//   - bool: true when both name one server.
func SameHost(first, second string) bool {
	return CanonicalHost(first) == CanonicalHost(second)
}

// CanonicalHost returns the one spelling used to compare https hosts.
//
// Parameters:
//   - host: hostname, including a port when present.
//
// Returns:
//   - string: lowercase host without port 443. Any other port is kept.
func CanonicalHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, defaultPortSuffix))
}
