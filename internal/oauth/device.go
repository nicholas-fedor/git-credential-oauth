// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
)

// devicePoll is the next poll of the token endpoint in a device grant.
type devicePoll struct {
	// request sends one token request. Its grant_type parameter selects the device
	// grant.
	request clientcredentials.Config

	// auth decides where the poll has the client ID.
	auth clientAuth

	// interval is the wait before the poll.
	interval time.Duration
}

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

// Error codes from the token endpoint that only a device grant has.
//
// See https://datatracker.ietf.org/doc/html/rfc8628#section-3.5.
const (
	// codePending means that the user has not decided yet.
	codePending = "authorization_pending"

	// codeSlowDown means that the polls come too fast.
	codeSlowDown = "slow_down"

	// codeAccessDenied means that the user declined.
	codeAccessDenied = "access_denied"

	// codeExpiredToken means that the device code expired.
	codeExpiredToken = "expired_token"
)

const (
	// grantDevice is the grant type of a device poll.
	grantDevice = "urn:ietf:params:oauth:grant-type:device_code"

	// defaultInterval is the wait before each poll when the server names none.
	defaultInterval = 5 * time.Second

	// slowDownStep is how much longer each wait gets after a slow_down.
	slowDownStep = 5 * time.Second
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

	return pollDevice(ctx, cfg, auth)
}

// pollDevice asks for the token once per interval until the user decides.
//
// The library's own loop cannot change the place for the client ID without losing
// a wait that slow_down made longer.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: OAuth client configuration. Its style is not used.
//   - auth: response from the device endpoint.
//
// Returns:
//   - Token: access token from the device grant.
//   - error: refusal by the user or the server, or an expired code.
func pollDevice(
	ctx context.Context,
	cfg oauth2.Config,
	auth *oauth2.DeviceAuthResponse,
) (Token, error) {
	if !auth.Expiry.IsZero() {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, auth.Expiry)
		defer cancel()
	}

	poll := newDevicePoll(cfg, auth)
	client := oauth2.NewClient(ctx, nil)

	for {
		select {
		case <-ctx.Done():
			return Token{}, fmt.Errorf("device access token: %w", ctx.Err())
		case <-time.After(poll.interval):
		}

		// A server can close an idle connection just as a poll is sent on it, and Go
		// does not send a POST again. A new connection for each poll avoids this.
		client.CloseIdleConnections()

		poll.request.AuthStyle = poll.auth.style()

		token, err := poll.request.Token(ctx)
		if err == nil {
			return FromOAuth2(token), nil
		}

		err = poll.adjust(err)
		if err != nil {
			return Token{}, fmt.Errorf("device access token: %w", quoteBody(err))
		}
	}
}

// newDevicePoll returns the first poll.
//
// Parameters:
//   - cfg: OAuth client configuration.
//   - auth: response from the device endpoint. A missing or unusable interval
//     means 5 seconds.
//
// Returns:
//   - *devicePoll: first poll.
func newDevicePoll(cfg oauth2.Config, auth *oauth2.DeviceAuthResponse) *devicePoll {
	poll := &devicePoll{
		request: clientcredentials.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			TokenURL:     cfg.Endpoint.TokenURL,
			Scopes:       cfg.Scopes,
			EndpointParams: url.Values{
				"grant_type":  {grantDevice},
				"device_code": {auth.DeviceCode},
				"client_id":   {cfg.ClientID},
			},
			AuthStyle: oauth2.AuthStyleAutoDetect,
		},
		auth:     clientAuth{refusal: nil, accepted: false},
		interval: defaultInterval,
	}

	if auth.Interval > 0 && auth.Interval <= math.MaxInt64/int64(time.Second) {
		poll.interval = time.Duration(auth.Interval) * time.Second
	}

	return poll
}

// adjust prepares the poll that follows a failed one.
//
// Parameters:
//   - err: error from the failed poll.
//
// Returns:
//   - error: nil when another poll can follow.
func (p *devicePoll) adjust(err error) error {
	answer, matched := errors.AsType[*oauth2.RetrieveError](err)
	if !matched {
		return err
	}

	switch answer.ErrorCode {
	case codePending:
		p.auth.accepted = true

		return nil
	case codeSlowDown:
		// A server can limit the rate before it looks for the client, so this answer
		// does not accept it.
		p.interval += slowDownStep

		return nil
	case codeAccessDenied, codeExpiredToken:
		return err
	default:
		return p.auth.fail(err)
	}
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
