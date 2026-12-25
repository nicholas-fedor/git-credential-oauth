// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"errors"
	"net/http"

	"golang.org/x/oauth2"
)

// clientAuth decides where a token request has the client ID and secret.
//
// The zero value starts with the request body, which every built-in forge reads.
// The header comes next, for a server that refuses the client in the body.
type clientAuth struct {
	// refusal is the answer that refused the client in the body.
	refusal error

	// accepted reports that the server knows the client, so a later error is about
	// something else.
	accepted bool
}

// Error codes from the token endpoint.
//
// See https://datatracker.ietf.org/doc/html/rfc6749#section-5.2.
const (
	// codeInvalidRequest means that a parameter is missing or not valid. Google
	// sends it when it finds no client ID.
	codeInvalidRequest = "invalid_request"

	// codeInvalidClient means that the server could not identify the client.
	codeInvalidClient = "invalid_client"

	// codeUnauthorizedClient means that the client may not use the grant.
	// Bitbucket also sends it when it finds no client ID and secret.
	codeUnauthorizedClient = "unauthorized_client"

	// codeInvalidGrant means that the code or refresh token is not valid.
	codeInvalidGrant = "invalid_grant"

	// codeUnsupportedGrant means that the server does not have the grant.
	codeUnsupportedGrant = "unsupported_grant_type"

	// codeInvalidScope means that a scope is not valid.
	codeInvalidScope = "invalid_scope"
)

// requestToken sends a token request, and sends it again with the client ID and
// secret in a header when the server refuses the client in the body.
//
// The library's own detection repeats a request after any error. A server that
// does not answer would then hold the caller for two timeouts.
//
// Parameters:
//   - cfg: OAuth client configuration. Its style is not used.
//   - send: sends one token request with the configuration it gets.
//
// Returns:
//   - *oauth2.Token: token from the token endpoint.
//   - error: failure of the request.
func requestToken(
	cfg oauth2.Config,
	send func(cfg oauth2.Config) (*oauth2.Token, error),
) (*oauth2.Token, error) {
	var auth clientAuth

	for {
		cfg.Endpoint.AuthStyle = auth.style()

		token, err := send(cfg)
		if err == nil {
			return token, nil
		}

		err = auth.fail(err)
		if err != nil {
			return nil, err
		}
	}
}

// fail records a failed request.
//
// Parameters:
//   - err: error from the request.
//
// Returns:
//   - error: nil when the request can be sent again with the next style.
//     Otherwise the error to report, which is the first one when the server
//     refuses the client in both places.
func (c *clientAuth) fail(err error) error {
	switch {
	case c.accepted, !refusesClient(err):
		return err
	case c.refusal != nil:
		return c.refusal
	default:
		c.refusal = err

		return nil
	}
}

// style returns the place for the client ID and secret in the next request.
//
// Returns:
//   - oauth2.AuthStyle: the body, or the header after the body was refused.
func (c *clientAuth) style() oauth2.AuthStyle {
	if c.refusal != nil {
		return oauth2.AuthStyleInHeader
	}

	return oauth2.AuthStyleInParams
}

// refusesClient reports whether the token endpoint may have refused the client
// itself.
//
// A standard error code decides at any status. Without one, a 4xx status counts
// unless it is a 408 or 429, which are about timing. A 5xx does not count, because
// the server may have used up the code or refresh token.
//
// Parameters:
//   - err: error from a token request.
//
// Returns:
//   - bool: true when the client ID may be in the wrong place. False when the
//     server did not answer.
func refusesClient(err error) bool {
	answer, matched := errors.AsType[*oauth2.RetrieveError](err)
	if !matched {
		return false
	}

	switch answer.ErrorCode {
	case codeInvalidRequest, codeInvalidClient, codeUnauthorizedClient:
		return true
	case codeInvalidGrant, codeUnsupportedGrant, codeInvalidScope:
		return false
	default:
		status := answer.Response.StatusCode

		return status >= http.StatusBadRequest && status < http.StatusInternalServerError &&
			status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
	}
}
