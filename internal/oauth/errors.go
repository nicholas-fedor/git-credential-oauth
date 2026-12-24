// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"errors"
	"strconv"

	"golang.org/x/oauth2"
)

var (
	// ErrStateMismatch is returned when the callback state does not match
	// the state sent to the authorization server.
	ErrStateMismatch = errors.New("state mismatch")

	// ErrIssuerMismatch is returned when the callback names an authorization
	// server other than the one the user was sent to.
	//
	// See https://datatracker.ietf.org/doc/html/rfc9207.
	ErrIssuerMismatch = errors.New("issuer mismatch")

	// ErrDeviceUnsupported is returned when device authorization was
	// requested for a provider that does not support it.
	//
	// See https://datatracker.ietf.org/doc/html/rfc8628.
	ErrDeviceUnsupported = errors.New("device authorization is not supported")

	// ErrMissingSecret is returned when the provider refuses the code grant
	// without a client secret and the client has none.
	ErrMissingSecret = errors.New("client secret is missing")

	// ErrUntrustedDevice is returned when a device authorization response could
	// send the user to another server.
	//
	// See https://datatracker.ietf.org/doc/html/rfc8628#section-3.2.
	ErrUntrustedDevice = errors.New("untrusted device sign-in")

	// errNilBrowser is returned when the code grant has no browser.
	errNilBrowser = errors.New("browser is nil")

	// errNilCallback is returned when the code grant has no callback factory.
	errNilCallback = errors.New("callback factory is nil")

	// errNilPrompter is returned when the device grant has no prompter.
	errNilPrompter = errors.New("prompter is nil")

	// errMissingCode is returned when the redirect has no authorization code.
	errMissingCode = errors.New("authorization code is missing")

	// errAuthorization is returned when the redirect carries an OAuth error.
	errAuthorization = errors.New("authorization error")

	// errEmptyState is returned when a nonce produces an empty state.
	errEmptyState = errors.New("generated state is empty")
)

// quoteBody quotes the response body that err prints, so a server cannot add
// lines of its own to the message.
//
// Only a response without an OAuth error code prints its body.
//
// Parameters:
//   - err: error from a token or device request. Its body is changed in place.
//
// Returns:
//   - error: err.
func quoteBody(err error) error {
	failed, matched := errors.AsType[*oauth2.RetrieveError](err)
	if matched {
		failed.Body = strconv.AppendQuote(nil, string(failed.Body))
	}

	return err
}
