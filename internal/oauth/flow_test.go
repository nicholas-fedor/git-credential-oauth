// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// stubCallback is a callback that waits for a query from the test. Without one,
// it waits until the context ends.
type stubCallback struct {
	waitErr  error
	closeErr error
	queries  chan url.Values
	redirect string
	closed   int
}

func (c *stubCallback) RedirectURL() string { return c.redirect }

// Wait returns the configured error or the next query.
func (c *stubCallback) Wait(ctx context.Context) (url.Values, error) {
	if c.waitErr != nil {
		return nil, c.waitErr
	}

	select {
	case query := <-c.queries:
		return query, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Close counts the call and returns the configured error.
func (c *stubCallback) Close() error {
	c.closed++

	return c.closeErr
}

// stubFactory starts a fixed callback.
type stubFactory struct {
	callback Callback
	err      error
}

// Start returns the configured callback or error.
//

func (f stubFactory) Start(context.Context, string, string) (Callback, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.callback, nil
}

// stubBrowser records the URL it was asked to open. One that stays open returns
// when the context ends.
type stubBrowser struct {
	err       error
	opened    string
	staysOpen bool
}

// Open records targetURL.
func (b *stubBrowser) Open(ctx context.Context, targetURL string) error {
	b.opened = targetURL

	if b.staysOpen {
		<-ctx.Done()

		return ctx.Err()
	}

	return b.err
}

var (
	errStub  = errors.New("stub failure")
	errClose = errors.New("close failure")
)

// TestAuthorizationURL checks the parameters the forge receives.
//
// The username can come from a submodule URL, so it must stay one value. An
// option must not be able to weaken PKCE either.
func TestAuthorizationURL(t *testing.T) {
	t.Parallel()

	const (
		username = "a+b@example.com&client_id=other&scope=delete_repo#x"
		verifier = "verifier-1234567890-1234567890-1234567890"
	)

	cfg := oauth2.Config{
		ClientID:    "id",
		Endpoint:    oauth2.Endpoint{AuthURL: "https://git.example.com/authorize"},
		RedirectURL: "http://127.0.0.1:1",
		Scopes:      []string{"a", "b"},
	}

	signInURL := authorizationURL(
		cfg, "state-1", verifier,
		[]oauth2.AuthCodeOption{
			oauth2.SetAuthURLParam("login", username),
			oauth2.SetAuthURLParam("code_challenge_method", "plain"),
		},
	)

	parsed, err := url.Parse(signInURL)
	require.NoError(t, err)
	assert.Equal(t, url.Values{
		"client_id":             {"id"},
		"code_challenge":        {oauth2.S256ChallengeFromVerifier(verifier)},
		"code_challenge_method": {"S256"},
		"login":                 {username},
		"redirect_uri":          {"http://127.0.0.1:1"},
		"response_type":         {"code"},
		"scope":                 {"a b"},
		"state":                 {"state-1"},
	}, parsed.Query())
}

// TestRedirectCode covers every way the redirect can be refused.
func TestRedirectCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantErr  error
		query    url.Values
		name     string
		wantCode string
	}{
		{
			name:     "a code",
			query:    url.Values{"code": {"c"}},
			wantCode: "c",
		},
		{
			name:    "no code",
			query:   url.Values{},
			wantErr: errMissingCode,
		},
		{
			name: "an issuer on the authorization host",
			query: url.Values{
				"code": {"c"}, "iss": {"https://Git.example.com/oauth"},
			},
			wantCode: "c",
		},
		{
			name: "an issuer that spells out the default port",
			query: url.Values{
				"code": {"c"}, "iss": {"https://git.example.com:443"},
			},
			wantCode: "c",
		},
		{
			name: "an issuer on another port",
			query: url.Values{
				"code": {"c"}, "iss": {"https://git.example.com:8443"},
			},
			wantErr: ErrIssuerMismatch,
		},
		{
			name: "an issuer on another host",
			query: url.Values{
				"code": {"c"}, "iss": {"https://codeberg.org"},
			},
			wantErr: ErrIssuerMismatch,
		},
		{
			name: "a second issuer on another host",
			query: url.Values{
				"code": {"c"}, "iss": {"https://git.example.com", "https://codeberg.org"},
			},
			wantErr: ErrIssuerMismatch,
		},
		{
			name:    "an empty issuer",
			query:   url.Values{"code": {"c"}, "iss": {""}},
			wantErr: ErrIssuerMismatch,
		},
		{
			name: "an error from another issuer",
			query: url.Values{
				"error": {"access_denied"}, "iss": {"https://codeberg.org"},
			},
			wantErr: ErrIssuerMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			code, err := redirectCode(tt.query, "https://git.example.com/authorize")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, code)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantCode, code)
		})
	}
}

// TestRedirectCodeReportsTheServersReason checks the message for a refused
// sign-in.
//
// The text comes from the server, so it must not add lines to the message.
func TestRedirectCodeReportsTheServersReason(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		query url.Values
		want  string
	}{
		"code only": {
			query: url.Values{"error": {"access_denied"}},
			want:  `authorization error: "access_denied"`,
		},
		"code and reason": {
			query: url.Values{
				"error":             {"server_error"},
				"error_description": {"a grant exists with different scope"},
			},
			want: `authorization error: "server_error": "a grant exists with different scope"`,
		},
		"line breaks": {
			query: url.Values{
				"error":             {"denied\nSign in again."},
				"error_description": {"no\r\nRun this."},
			},
			want: `authorization error: "denied\nSign in again.": "no\r\nRun this."`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			code, err := redirectCode(tt.query, "https://git.example.com/authorize")
			require.EqualError(t, err, tt.want)

			refused, matched := errors.AsType[*AuthorizationError](err)
			require.True(t, matched)
			assert.Equal(t, tt.query.Get("error"), refused.Code)
			assert.Equal(t, tt.query.Get("error_description"), refused.Reason)
			assert.Empty(t, code)
		})
	}
}

// TestStartCodeCallback covers the start failures.
func TestStartCodeCallback(t *testing.T) {
	t.Parallel()

	_, err := startCodeCallback(t.Context(), stubFactory{err: errStub}, "", "s")
	require.ErrorIs(t, err, errStub)

	_, err = startCodeCallback(t.Context(), stubFactory{}, "", "s")
	require.ErrorIs(t, err, errNilCallback)

	callback := &stubCallback{redirect: "http://127.0.0.1:1"}
	got, err := startCodeCallback(t.Context(), stubFactory{callback: callback}, "", "s")
	require.NoError(t, err)
	assert.Same(t, callback, got)
}

// TestAwaitRedirect checks that only the redirect completes the wait. The
// browser command can end long before it or still run when it arrives.
func TestAwaitRedirect(t *testing.T) {
	t.Parallel()

	const page = "https://git.example.com/authorize"

	tests := map[string]*stubBrowser{
		"after the browser command ends": {},
		"while the browser command runs": {staysOpen: true},
	}

	for name, browser := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				type result struct {
					err   error
					query url.Values
				}

				callback := &stubCallback{queries: make(chan url.Values, 1)}
				results := make(chan result, 1)

				go func() {
					query, err := awaitRedirect(t.Context(), browser, callback, page)
					results <- result{err: err, query: query}
				}()

				// The browser command has ended or blocks from here on.
				synctest.Wait()
				require.Equal(t, page, browser.opened)
				require.Empty(t, results, "the wait ended before the redirect")

				want := url.Values{"code": {"c"}}
				callback.queries <- want

				got := <-results
				require.NoError(t, got.err)
				assert.Equal(t, want, got.query)
			})
		})
	}
}

// TestAwaitRedirectReportsAFailure covers a browser that does not open and a
// callback that fails.
func TestAwaitRedirectReportsAFailure(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		browser  *stubBrowser
		callback *stubCallback
		want     string
	}{
		"browser does not open": {
			browser: &stubBrowser{err: errStub}, callback: &stubCallback{},
			want: "open browser: stub failure",
		},
		"wait fails while the browser command runs": {
			browser: &stubBrowser{staysOpen: true}, callback: &stubCallback{waitErr: errStub},
			want: "wait for callback: stub failure",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			query, err := awaitRedirect(t.Context(), tt.browser, tt.callback, "https://git.example.com")
			require.EqualError(t, err, tt.want)
			assert.Nil(t, query)
		})
	}
}

// TestAwaitRedirectStopsWhenCanceled checks that Ctrl-C ends the wait, although
// the browser command still runs. It is not reported as a browser failure.
func TestAwaitRedirectStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := awaitRedirect(ctx, &stubBrowser{staysOpen: true}, &stubCallback{}, "https://git.example.com")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "wait for callback")
}

// TestAcquireCodeClosesTheCallbackOnEveryPath checks the listener never leaks.
func TestAcquireCodeClosesTheCallbackOnEveryPath(t *testing.T) {
	t.Parallel()

	for name, acq := range map[string]func(*stubCallback) *ConfigAcquirer{
		"browser fails": func(callback *stubCallback) *ConfigAcquirer {
			return &ConfigAcquirer{Browser: &stubBrowser{err: errStub}, Callback: stubFactory{callback: callback}}
		},
		"wait fails": func(callback *stubCallback) *ConfigAcquirer {
			callback.waitErr = errStub

			return &ConfigAcquirer{Browser: &stubBrowser{}, Callback: stubFactory{callback: callback}}
		},
	} {
		callback := &stubCallback{redirect: "http://127.0.0.1:1", closeErr: errClose}

		_, err := acq(callback).acquireCode(t.Context(), oauth2.Config{}, Input{})
		require.ErrorIs(t, err, errStub, name)
		require.ErrorIs(t, err, errClose, "%s: the close error is reported too", name)
		assert.Equal(t, 1, callback.closed, name)
	}
}

// TestAcquireCodeNeedsARequiredSecret checks the grant stops before it looks for a
// browser when the provider asks for a secret the client does not have.
func TestAcquireCodeNeedsARequiredSecret(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		want     error
		secret   string
		required bool
	}{
		"required and missing": {required: true, want: ErrMissingSecret},
		"required and set":     {secret: "secret", required: true, want: errNilBrowser},
		"not required":         {want: errNilBrowser},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := (&ConfigAcquirer{}).acquireCode(
				t.Context(), oauth2.Config{ClientSecret: tt.secret}, Input{SecretRequired: tt.required},
			)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// TestAcquireCodeStopsOnAStateFailure covers a broken nonce source.
func TestAcquireCodeStopsOnAStateFailure(t *testing.T) {
	t.Parallel()

	acq := &ConfigAcquirer{
		Browser:  &stubBrowser{},
		Callback: stubFactory{err: errStub},
		Nonce:    func() (string, error) { return "", errClose },
	}

	_, err := acq.acquireCode(t.Context(), oauth2.Config{}, Input{})
	require.ErrorIs(t, err, errClose)
}

// TestExchangeCodeSendsTheVerifier checks the PKCE proof reaches the forge.
func TestExchangeCodeSendsTheVerifier(t *testing.T) {
	t.Parallel()

	var form url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}

		form = r.PostForm

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer","refresh_token":"ref"}`))
	}))
	t.Cleanup(server.Close)

	cfg := oauth2.Config{
		ClientID: "id",
		Endpoint: oauth2.Endpoint{TokenURL: server.URL},
	}

	token, err := exchangeCode(t.Context(), cfg, server.Client(), "code-1", "verifier-1")
	require.NoError(t, err)

	assert.Equal(t, "tok", token.AccessToken)
	assert.Equal(t, "ref", token.RefreshToken)
	assert.Equal(t, "code-1", form.Get("code"))
	assert.Equal(t, "verifier-1", form.Get("code_verifier"))
	assert.Empty(t, form.Get("client_secret"), "no secret is sent when none is configured")
}

// TestTokenRequestsFollowARedirect checks a token endpoint that redirects to one
// that takes the client ID only in a header.
func TestTokenRequestsFollowARedirect(t *testing.T) {
	t.Parallel()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/header-only" {
			http.Redirect(w, r, "/header-only", http.StatusTemporaryRedirect)

			return
		}

		w.Header().Set("Content-Type", "application/json")

		if id, _, _ := r.BasicAuth(); id != "id" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))

			return
		}

		_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"bearer"}`))
	}))

	cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{TokenURL: "https://git.example.com/token"}}

	_, err := exchangeCode(t.Context(), cfg, server.Client(), "code-1", "verifier-1")
	require.NoError(t, err)

	_, err = (&ConfigAcquirer{Doer: server.Client()}).refresh(t.Context(), cfg, "refresh-1")
	require.NoError(t, err)
}

// TestExchangeCodeReportsARejection covers a forge that refuses the code.
func TestExchangeCodeReportsARejection(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	t.Cleanup(server.Close)

	cfg := oauth2.Config{Endpoint: oauth2.Endpoint{TokenURL: server.URL}}

	_, err := exchangeCode(t.Context(), cfg, server.Client(), "code-1", "verifier-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exchange code")
	assert.Contains(t, err.Error(), "invalid_grant")
}

// TestExchangeCodeQuotesTheBody covers a response that is not an OAuth error.
//
// The body is printed as is, so a line break in it could pass for a line of
// this program's own.
func TestExchangeCodeQuotesTheBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway\r\nSign in again."))
	}))
	t.Cleanup(server.Close)

	cfg := oauth2.Config{Endpoint: oauth2.Endpoint{TokenURL: server.URL}}

	_, err := exchangeCode(t.Context(), cfg, server.Client(), "code-1", "verifier-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"bad gateway\r\nSign in again."`)
}
