// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sync"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
)

// Acquire obtains a token, trying refresh before an interactive grant.
//
// Refresh failure is logged and does not fail the call. Device without
// provider support returns [ErrDeviceUnsupported] without contacting the
// authorization server. Otherwise the authorization-code grant runs with
// mandatory PKCE S256. It returns [ErrMissingSecret] before the browser opens
// when the provider requires a client secret and cfg has none.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: client and endpoint configuration.
//   - in: grant selection and refresh token.
//
// Returns:
//   - Token: acquired credentials.
//   - error: non-nil when no grant succeeds.
func (a *ConfigAcquirer) Acquire(
	ctx context.Context,
	cfg oauth2.Config,
	in Input,
) (Token, error) {
	a.logger().Debug(ctx, "acquiring token",
		"refresh", in.RefreshToken != "",
		"device", in.Device,
		"device_flow", cfg.Endpoint.DeviceAuthURL != "",
		"pkce", in.PKCE,
	)

	if in.RefreshToken != "" {
		token, err := a.refresh(ctx, cfg, in.RefreshToken)
		if err == nil {
			return token, nil
		}

		a.logger().Warn(ctx, "refresh failed", "err", err)
	}

	if in.Device {
		return a.acquireDevice(ctx, cfg, in)
	}

	return a.acquireCode(ctx, cfg, in)
}

// refresh exchanges a refresh token for a new access token.
//
// A provider that rotates refresh tokens returns a new one here, and the value
// that was sent is then spent. FromRefresh records which happened so the caller
// can discard a stored token that can no longer be exchanged.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: OAuth client configuration.
//   - refreshToken: refresh token from a previous grant.
//
// Returns:
//   - Token: refreshed access token.
//   - error: token endpoint failure.
func (a *ConfigAcquirer) refresh(
	ctx context.Context,
	cfg oauth2.Config,
	refreshToken string,
) (Token, error) {
	ctx = withDoer(ctx, a.Doer)

	token, err := requestToken(cfg, func(cfg oauth2.Config) (*oauth2.Token, error) {
		return cfg.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken}).Token()
	})
	if err != nil {
		return Token{}, fmt.Errorf("refresh token: %w", err)
	}

	return FromRefresh(token, refreshToken), nil
}

// acquireCode runs the authorization-code grant with PKCE S256.
//
// The callback is always closed. Browser and callback errors are returned.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: OAuth client configuration.
//   - in: grant selection, including the auth URL suffix.
//
// Returns:
//   - Token: access token from the code exchange.
//   - error: missing client secret, browser, or callback, issuer mismatch, or
//     exchange failure.
func (a *ConfigAcquirer) acquireCode(
	ctx context.Context,
	cfg oauth2.Config,
	in Input,
) (Token, error) {
	if in.SecretRequired && cfg.ClientSecret == "" {
		return Token{}, ErrMissingSecret
	}

	if a == nil || a.Browser == nil {
		return Token{}, errNilBrowser
	}

	if a.Callback == nil {
		return Token{}, errNilCallback
	}

	state, err := newState(a.Nonce)
	if err != nil {
		return Token{}, err
	}

	verifier := oauth2.GenerateVerifier()

	callback, err := startCodeCallback(ctx, a.Callback, cfg.RedirectURL, state)
	if err != nil {
		return Token{}, err
	}

	// The configured redirect can name port 0. The host must get the port in use.
	cfg.RedirectURL = callback.RedirectURL()

	query, err := awaitRedirect(
		ctx, a.Browser, callback, authorizationURL(cfg, state, verifier, in.AuthOptions),
	)
	if err != nil {
		return Token{}, errors.Join(err, closeCallback(callback))
	}

	code, err := redirectCode(query, cfg.Endpoint.AuthURL)
	if err != nil {
		return Token{}, errors.Join(err, closeCallback(callback))
	}

	token, err := exchangeCode(ctx, cfg, a.Doer, code, verifier)

	return token, errors.Join(err, closeCallback(callback))
}

// startCodeCallback starts the loopback listener.
//
// A nil listener is an error. The caller closes a non-nil callback.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - factory: callback listener factory.
//   - redirectURL: configured redirect URI.
//   - state: CSRF state that the redirect must carry.
//
// Returns:
//   - Callback: listening callback.
//   - error: start failure or a nil callback.
//
//nolint:ireturn // CallbackFactory.Start returns the consumer interface.
func startCodeCallback(
	ctx context.Context,
	factory CallbackFactory,
	redirectURL string,
	state string,
) (Callback, error) {
	callback, err := factory.Start(ctx, redirectURL, state)
	if err != nil {
		return nil, fmt.Errorf("start callback: %w", err)
	}

	if callback == nil {
		return nil, errNilCallback
	}

	return callback, nil
}

// authorizationURL returns the URL of the sign-in page.
//
// The request always uses PKCE with S256.
//
// Parameters:
//   - cfg: OAuth client configuration with the address of the listener.
//   - state: CSRF state.
//   - verifier: PKCE verifier.
//   - options: extra authorization URL parameters.
//
// Returns:
//   - string: URL of the sign-in page.
func authorizationURL(
	cfg oauth2.Config,
	state string,
	verifier string,
	options []oauth2.AuthCodeOption,
) string {
	// The last option wins, so nothing can replace the PKCE challenge.
	return cfg.AuthCodeURL(
		state,
		append(slices.Clone(options), oauth2.S256ChallengeOption(verifier))...,
	)
}

// awaitRedirect opens the sign-in page and waits for the redirect.
//
// Both waits run at the same time, because the opener can block until the browser
// closes. A browser that does not open ends the wait for the redirect.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - browser: opener for the sign-in page.
//   - callback: listener waiting for the redirect.
//   - signInURL: URL of the sign-in page.
//
// Returns:
//   - [url.Values]: query values from the redirect.
//   - error: browser open failure or wait failure.
func awaitRedirect(
	ctx context.Context,
	browser Browser,
	callback Callback,
	signInURL string,
) (url.Values, error) {
	waiting, stop := context.WithCancelCause(ctx)

	var opening sync.WaitGroup

	opening.Go(func() {
		err := browser.Open(waiting, signInURL)
		if err != nil {
			stop(err)
		}
	})

	// Deferred calls run in reverse, so the browser wait ends before it is joined.
	defer opening.Wait()
	defer stop(nil)

	query, err := callback.Wait(waiting)
	if err == nil {
		return query, nil
	}

	// Only the browser ends this wait while the sign-in itself goes on.
	if waiting.Err() != nil && ctx.Err() == nil {
		return nil, fmt.Errorf("open browser: %w", context.Cause(waiting))
	}

	return nil, fmt.Errorf("wait for callback: %w", err)
}

// redirectCode returns the code from a redirect. It checks issuer and error first.
//
// Parameters:
//   - query: query values from the redirect.
//   - authURL: authorization endpoint the user was sent to.
//
// Returns:
//   - string: authorization code.
//   - error: issuer mismatch, missing code, or an *AuthorizationError when the
//     server refused the sign-in.
func redirectCode(query url.Values, authURL string) (string, error) {
	err := checkIssuer(query["iss"], authURL)
	if err != nil {
		return "", err
	}

	if authErr := query.Get("error"); authErr != "" {
		return "", &AuthorizationError{
			Code:   authErr,
			Reason: query.Get("error_description"),
		}
	}

	code := query.Get("code")
	if code == "" {
		return "", errMissingCode
	}

	return code, nil
}

// checkIssuer rejects a redirect that came from another authorization server.
//
// RFC 9207 has a server name itself in the iss parameter, so a client sent on
// to a second server can tell that the code is not from the first. Hosts are
// compared rather than whole issuers, because the issuer path is known only for
// a server that publishes metadata. A redirect without iss is accepted, because
// not every forge sends it.
//
// Parameters:
//   - issuers: every iss value on the redirect.
//   - authURL: authorization endpoint the user was sent to.
//
// Returns:
//   - error: ErrIssuerMismatch when an issuer is on another host.
func checkIssuer(issuers []string, authURL string) error {
	if len(issuers) == 0 {
		return nil
	}

	expected, err := url.Parse(authURL)
	if err != nil {
		return fmt.Errorf("parse authorization URL: %w", err)
	}

	for _, issuer := range issuers {
		parsed, err := url.Parse(issuer)
		if err != nil || !httpsurl.SameHost(parsed.Host, expected.Host) {
			return fmt.Errorf(
				"%w: signed in at %q, answered by %q",
				ErrIssuerMismatch, expected.Host, issuer,
			)
		}
	}

	return nil
}

// exchangeCode trades the authorization code for a token.
//
// Parameters:
//   - ctx: cancellation and deadline.
//   - cfg: OAuth client configuration with the resolved redirect URL.
//   - doer: HTTP client. Nil uses the default client.
//   - code: authorization code.
//   - verifier: PKCE verifier.
//
// Returns:
//   - Token: access token from the token endpoint.
//   - error: exchange failure.
func exchangeCode(
	ctx context.Context,
	cfg oauth2.Config,
	doer Doer,
	code string,
	verifier string,
) (Token, error) {
	ctx = withDoer(ctx, doer)

	exchanged, err := requestToken(cfg, func(cfg oauth2.Config) (*oauth2.Token, error) {
		return cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	})
	if err != nil {
		return Token{}, fmt.Errorf("exchange code: %w", quoteBody(err))
	}

	return FromOAuth2(exchanged), nil
}
