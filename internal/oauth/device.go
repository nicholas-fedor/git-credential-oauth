// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
)

// Characters allowed in the text a device endpoint sends for the user.
const (
	// codeCharacters are the characters allowed in a code from a server the user
	// did not name.
	codeCharacters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-"

	// urlCharacters are the characters a URL can hold.
	//
	// See https://datatracker.ietf.org/doc/html/rfc3986#section-2.
	urlCharacters = codeCharacters + "._~:/?#[]@!$&'()*+,;=%"
)

// acquireDevice runs the RFC 8628 device authorization grant.
//
// DeviceAuth is not called when the provider does not support the grant.
// An untrusted response is refused before the user sees a code. PromptDevice
// errors abort the grant before polling for a token.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: OAuth client configuration. An empty device URL returns
//     ErrDeviceUnsupported.
//   - in: whether the user named the device endpoint's server.
//
// Returns:
//   - Token: access token from the device grant.
//   - error: unsupported device flow, untrusted response, prompt failure, or
//     token endpoint failure.
func (a *ConfigAcquirer) acquireDevice(
	ctx context.Context,
	cfg oauth2.Config,
	in Input,
) (Token, error) {
	if cfg.Endpoint.DeviceAuthURL == "" {
		return Token{}, ErrDeviceUnsupported
	}

	if a == nil || a.Prompter == nil {
		return Token{}, errNilPrompter
	}

	ctx = withDoer(ctx, a.Doer)

	auth, err := cfg.DeviceAuth(ctx)
	if err != nil {
		return Token{}, fmt.Errorf("device auth: %w", quoteBody(err))
	}

	err = checkDeviceAuth(auth, cfg.Endpoint.DeviceAuthURL, in)
	if err != nil {
		return Token{}, err
	}

	err = a.Prompter.PromptDevice(
		ctx,
		auth.UserCode,
		auth.VerificationURI,
		auth.VerificationURIComplete,
	)
	if err != nil {
		return Token{}, fmt.Errorf("prompt device: %w", err)
	}

	token, err := cfg.DeviceAccessToken(ctx, auth)
	if err != nil {
		return Token{}, fmt.Errorf("device access token: %w", quoteBody(err))
	}

	return FromOAuth2(token), nil
}

// checkDeviceAuth rejects a response that could send the user to another
// server.
//
// A hostile server can request a device code from GitHub and pass it on with
// GitHub's address. The hostile server then collects the token when the user
// approves. RFC 8628 section 3.2 puts the sign-in page on the authorization
// server, so a page on another host is refused.
//
// The code is limited to letters, digits, and hyphens, because it is printed
// beside the address and could otherwise name another one.
//
// Neither limit applies when the user named the endpoint's server, because some
// providers keep the page on a separate host. The page must still use https.
//
// Parameters:
//   - auth: response from the device endpoint.
//   - endpoint: device endpoint that sent the response.
//   - in: grant selection. DeviceHostConfigured lifts the host and code limits.
//
// Returns:
//   - error: ErrUntrustedDevice when the response is refused.
func checkDeviceAuth(auth *oauth2.DeviceAuthResponse, endpoint string, in Input) error {
	host, err := pageHost(auth.VerificationURI)
	if err != nil {
		return err
	}

	completeHost, err := pageHost(cmp.Or(auth.VerificationURIComplete, auth.VerificationURI))
	if err != nil {
		return err
	}

	if in.DeviceHostConfigured {
		return nil
	}

	expected, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("parse device authorization URL: %w", err)
	}

	for _, actual := range []string{host, completeHost} {
		if !forge.SameHost(actual, expected.Host) {
			return fmt.Errorf(
				"%w: the sign-in page is on %q, not %q",
				ErrUntrustedDevice, actual, expected.Host,
			)
		}
	}

	if strings.Trim(auth.UserCode, codeCharacters) != "" {
		return fmt.Errorf(
			"%w: the code may hold only letters, digits, and hyphens",
			ErrUntrustedDevice,
		)
	}

	return nil
}

// pageHost returns the host of a sign-in page.
//
// The address is printed for the user. A user part, or a character that a URL
// must percent-encode, could make it look like another server's address, so an
// address with either one is refused.
//
// Parameters:
//   - page: address of the sign-in page.
//
// Returns:
//   - string: host, including a port when present.
//   - error: ErrUntrustedDevice when page is not a plain https URL.
func pageHost(page string) (string, error) {
	parsed, err := url.Parse(page)

	switch {
	case err != nil,
		parsed.Scheme != "https",
		parsed.User != nil,
		parsed.Hostname() == "",
		// url.Parse accepts some characters that a URL must percent-encode.
		strings.Trim(page, urlCharacters) != "":
		return "", fmt.Errorf("%w: the sign-in page is not a plain https URL", ErrUntrustedDevice)
	default:
		return parsed.Host, nil
	}
}
