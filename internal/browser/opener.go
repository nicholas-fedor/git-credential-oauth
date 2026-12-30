// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
)

// Opener opens an https URL in the user's browser.
type Opener struct {
	// launch hands a checked URL to the operating system.
	//
	// Nil uses xdg-open on Linux, open on macOS, and ShellExecuteW on Windows.
	launch func(targetURL string) error
}

// schemeHTTPS is the only URL scheme that is opened.
const schemeHTTPS = "https"

var (
	// ErrNoBrowser is returned when the command that opens a browser is not on
	// PATH.
	ErrNoBrowser = errors.New("browser command not found")

	// errUnsafeURL is returned for anything but an https URL with a host.
	errUnsafeURL = errors.New("not a valid https URL")
)

// Open opens targetURL in the user's browser.
//
// It can block until the browser closes, because some systems keep the opener
// command running. It returns when ctx ends and leaves the browser open.
//
// Characters that are not allowed in a URL are percent-encoded first.
//
// Parameters:
//   - ctx: cancellation and deadline. Nothing opens when it has already ended.
//   - targetURL: https URL to open.
//
// Returns:
//   - error: targetURL is not an https URL with a host, [ErrNoBrowser] when the
//     browser command is missing, a launch failure, or the end of ctx.
func (o *Opener) Open(ctx context.Context, targetURL string) error {
	// Encode first, so the URL that is checked is the one that is opened.
	escaped := escapeURL(targetURL)

	parsed, err := url.Parse(escaped)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnsafeURL, err)
	}

	// The operating system runs a program when it is given a path to one.
	if parsed.Scheme != schemeHTTPS || parsed.Hostname() == "" {
		return fmt.Errorf("%w: %q", errUnsafeURL, targetURL)
	}

	open := o.launch
	if open == nil {
		open = launch
	}

	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("start browser: %w", err)
	}

	// The buffer lets the launch finish when nothing waits for its result.
	opened := make(chan error, 1)

	go func() { opened <- open(escaped) }()

	select {
	case err = <-opened:
		return err
	case <-ctx.Done():
		return fmt.Errorf("start browser: %w", ctx.Err())
	}
}

// escapeURL percent-encodes the characters a URL may not contain.
//
// Windows puts the URL in the browser's command line, where a quote, space, or
// backslash could start another argument. Valid URLs are returned unchanged.
//
// Parameters:
//   - targetURL: URL to encode.
//
// Returns:
//   - string: URL that holds only characters RFC 3986 allows.
func escapeURL(targetURL string) string {
	// This matches a percent-encoded byte, or one character that RFC 3986 does
	// not allow in a URL. It is compiled here because most runs open no browser.
	escapable := regexp.MustCompile(
		`%[0-9A-Fa-f]{2}|[^A-Za-z0-9\-._~:/?#\[\]@!$&'()*+,;=]`,
	)

	return escapable.ReplaceAllStringFunc(targetURL, func(match string) string {
		// A longer match that starts with a percent sign is already encoded.
		if len(match) > 1 && match[0] == '%' {
			return match
		}

		return url.PathEscape(match)
	})
}
