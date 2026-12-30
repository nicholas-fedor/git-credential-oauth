// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"golang.org/x/oauth2"
)

// clientFrom returns the bounded client that sends the requests for ctx.
//
// Parameters:
//   - ctx: context bound by withDoer.
//
// Returns:
//   - *http.Client: client with the timeout and the redirect policy.
func clientFrom(t *testing.T, ctx context.Context) *http.Client {
	t.Helper()

	client, ok := ctx.Value(oauth2.HTTPClient).(*http.Client)
	require.True(t, ok, "no client bound to the context")

	transport, ok := client.Transport.(answerTransport)
	require.True(t, ok, "the answer is not read by the transport")

	return transport.client
}

// TestWithDoerBoundsAnUnboundedClient is the regression this package guards.
//
// http.Client has no default timeout, so an endpoint that accepts a connection
// and never answers would block the git operation forever. The user cannot
// interrupt it because git is waiting on this process for a credential.
func TestWithDoerBoundsAnUnboundedClient(t *testing.T) {
	t.Parallel()

	ctx := withDoer(t.Context(), &http.Client{})

	assert.Equal(t, requestTimeout, clientFrom(t, ctx).Timeout)
}

// TestWithDoerKeepsAnExistingTimeout checks a caller choice is not overridden.
func TestWithDoerKeepsAnExistingTimeout(t *testing.T) {
	t.Parallel()

	const chosen = 30 * time.Second

	ctx := withDoer(t.Context(), &http.Client{Timeout: chosen})

	assert.Equal(t, chosen, clientFrom(t, ctx).Timeout)
}

// TestWithDoerDoesNotMutateTheCallerClient checks the bound client is a copy.
//
// Setting Timeout on the caller's client would change behavior for anything
// else sharing it.
func TestWithDoerDoesNotMutateTheCallerClient(t *testing.T) {
	t.Parallel()

	caller := &http.Client{}

	withDoer(t.Context(), caller)

	assert.Equal(t, time.Duration(0), caller.Timeout, "caller client was mutated")
}

// TestExchangeCodeRefusesACleartextRedirect keeps the code off plain http.
func TestExchangeCodeRefusesACleartextRedirect(t *testing.T) {
	t.Parallel()

	var reached atomic.Bool

	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		reached.Store(true)
	}))
	t.Cleanup(plain.Close)

	server := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusTemporaryRedirect))
	t.Cleanup(server.Close)

	client := server.Client()

	_, err := exchangeCode(t.Context(), oauth2.Config{
		ClientID: "id",
		Endpoint: oauth2.Endpoint{TokenURL: server.URL},
	}, client, "code", "verifier")

	require.ErrorContains(t, err, "redirect refused")
	assert.False(t, connectionLost(err), "a refused redirect is an answer")
	assert.False(t, reached.Load(), "the code was sent in cleartext")
	assert.Nil(t, client.CheckRedirect, "caller client was mutated")
}

// TestWithDoerBoundsAWrappedTransport covers the non-client Doer path.
func TestWithDoerBoundsAWrappedTransport(t *testing.T) {
	t.Parallel()

	ctx := withDoer(t.Context(), stubDoer{})

	client := clientFrom(t, ctx)
	assert.Equal(t, requestTimeout, client.Timeout)
	assert.NotNil(t, client.Transport, "the wrapped transport is still used")
}

// TestWithDoerKeepsAWrappedTransport covers the transport wiring.
func TestWithDoerKeepsAWrappedTransport(t *testing.T) {
	t.Parallel()

	ctx := withDoer(t.Context(), stubDoer{})

	_, ok := clientFrom(t, ctx).Transport.(doerTransport)
	assert.True(t, ok, "a non-client Doer is wrapped in a transport")
}

// TestWithDoerLeavesContextAloneWhenNoDoer is documented behavior.
//
// A nil Doer means the caller wants the oauth2 default, which has no timeout
// either. That is the caller's choice to make, not this function's.
func TestWithDoerLeavesContextAloneWhenNoDoer(t *testing.T) {
	t.Parallel()

	ctx := withDoer(t.Context(), nil)

	assert.Nil(t, ctx.Value(oauth2.HTTPClient))
}

// TestRequestTimeoutIsLongEnoughForASlowProvider documents the choice.
//
// A token exchange is one request and one response. Two minutes is generous for
// that, and short enough that a stuck socket is reported rather than hanging.
func TestRequestTimeoutIsLongEnoughForASlowProvider(t *testing.T) {
	t.Parallel()

	assert.Positive(t, requestTimeout)
	assert.LessOrEqual(t, requestTimeout, 5*time.Minute, "not long enough to break a slow provider")
}

// TestAnswerTransportClosesTheBody checks that the body from the server is closed,
// although the caller gets one in memory.
func TestAnswerTransportClosesTheBody(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		body    io.Reader
		wantErr error
		want    int
	}{
		"whole answer":     {body: strings.NewReader("answer"), want: len("answer")},
		"answer too large": {body: strings.NewReader(strings.Repeat("a", answerLimit+1)), want: answerLimit},
		"failed read":      {body: iotest.ErrReader(errStub), wantErr: errStub},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			body := &closeRecorder{Reader: tt.body}
			client := &http.Client{Transport: doerTransport{doer: bodyDoer{body: body}}}

			req, err := http.NewRequestWithContext(
				t.Context(), http.MethodPost, "https://git.example.com/token", http.NoBody,
			)
			require.NoError(t, err)

			resp, err := answerTransport{client: client}.RoundTrip(req)
			assert.True(t, body.closed)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)

			defer func() { _ = resp.Body.Close() }()

			answer, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.Len(t, answer, tt.want)
		})
	}
}

// closeRecorder is a body that records whether it was closed.
type closeRecorder struct {
	io.Reader

	closed bool
}

// Close records the call.
func (r *closeRecorder) Close() error {
	r.closed = true

	return nil
}

// bodyDoer is a Doer that answers with a fixed body.
type bodyDoer struct {
	body io.ReadCloser
}

// Do returns the body without sending anything.
func (d bodyDoer) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: d.body}, nil
}

// stubDoer is a Doer that is not an [http.Client].
type stubDoer struct{}

// Do reports success without sending anything.
//
// Parameters:
//   - req: request the caller offered.
//
// Returns:
//   - *[http.Response]: empty successful response.
//   - error: always nil.
func (stubDoer) Do(_ *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK}, nil
}
