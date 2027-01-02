// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
)

// Doer sends an HTTP request.
//
// [http.Client] implements Doer. A non-nil Doer is injected through
// [oauth2.HTTPClient] so token requests use the caller's transport.
type Doer interface {
	// Do sends req and returns the response.
	//
	// Parameters:
	//   - req: request to send.
	//
	// Returns:
	//   - *[http.Response]: response. The caller closes the body.
	//   - error: non-nil when the request cannot be sent.
	Do(req *http.Request) (*http.Response, error)
}

// doerTransport adapts a Doer to an [http.RoundTripper].
type doerTransport struct {
	doer Doer
}

// answerTransport sends requests through a client and reads the whole answer
// before it returns.
//
// The oauth2 package reports a failed read as text only. A read that fails here is
// a failed request instead, which keeps the cause.
type answerTransport struct {
	client *http.Client
}

// noAnswerError marks a request that got no complete answer. It has the text of its
// cause.
type noAnswerError struct {
	cause error
}

// answerLimit is the most bytes read from an answer, which is the limit of the
// oauth2 package.
const answerLimit = 1 << 20

// requestTimeout bounds a single OAuth exchange.
//
// [http.Client] has no default timeout, so an endpoint that accepts a
// connection and then never answers would block the whole git operation
// indefinitely. The user has no way to interrupt it, because the process is
// git's child and git is waiting on the credential.
//
// A device grant already polls for as long as the grant lives, so this bounds
// one exchange rather than the grant.
const requestTimeout = 2 * time.Minute

// Compile-time check that the standard client is a Doer.
var _ Doer = (*http.Client)(nil)

// RoundTrip sends req through the wrapped Doer.
//
// Parameters:
//   - req: request to send.
//
// Returns:
//   - *[http.Response]: response from the Doer.
//   - error: non-nil when the Doer fails.
func (t doerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.doer.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	return resp, nil
}

// CloseIdleConnections closes the idle connections of the client.
//
// [http.Client.CloseIdleConnections] calls it.
func (t answerTransport) CloseIdleConnections() {
	t.client.CloseIdleConnections()
}

// RoundTrip sends req, follows its redirects, and reads the answer.
//
// Parameters:
//   - req: request to send.
//
// Returns:
//   - *[http.Response]: response with its body in memory.
//   - error: refused redirect, or a noAnswerError when the request or the read
//     fails.
func (t answerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	//nolint:gosec // A transport sends the request that it is given.
	resp, err := t.client.Do(req)
	if err != nil {
		// The client that uses this transport adds the method and URL again.
		if failed, matched := errors.AsType[*url.Error](err); matched {
			err = failed.Err
		}

		// Only a refused redirect has both a response and an error.
		if resp != nil {
			_ = resp.Body.Close()

			return nil, fmt.Errorf("follow redirect: %w", err)
		}

		return nil, noAnswerError{cause: err}
	}

	received := resp.Body
	defer func() { _ = received.Close() }()

	body, err := io.ReadAll(io.LimitReader(received, answerLimit))
	if err != nil {
		return nil, noAnswerError{cause: fmt.Errorf("read answer: %w", err)}
	}

	resp.Body = io.NopCloser(bytes.NewReader(body))

	return resp, nil
}

// Error returns the text of the cause.
//
// Returns:
//   - string: text of the cause.
func (e noAnswerError) Error() string {
	return e.cause.Error()
}

// Unwrap returns the cause.
//
// Returns:
//   - error: reason that there is no answer.
func (e noAnswerError) Unwrap() error {
	return e.cause
}

// boundClient returns a copy of client that is safe for OAuth requests.
//
// A client with no timeout gets a 2-minute one. A redirect to a cleartext URL or
// another host is refused, because a 307 or 308 response would resend the code
// or refresh token and the client secret to it. The copy keeps both settings off
// a client the caller may share.
//
// Parameters:
//   - client: client to copy.
//
// Returns:
//   - *[http.Client]: client with a timeout and the forge redirect policy.
func boundClient(client *http.Client) *http.Client {
	bounded := *client

	bounded.CheckRedirect = forge.CheckRedirect

	if bounded.Timeout == 0 {
		bounded.Timeout = requestTimeout
	}

	return &bounded
}

// withDoer returns ctx bound to doer as the oauth2 HTTP client.
//
// A nil doer leaves ctx unchanged. Any Doer other than a [http.Client] is
// wrapped in a client whose transport calls Do. Either way a request has a timeout
// and follows redirects only to https on the same host. It fails with a
// noAnswerError when it gets no complete answer.
//
// Parameters:
//   - ctx: parent context.
//   - doer: HTTP client. Nil leaves ctx unchanged.
//
// Returns:
//   - [context.Context]: ctx carrying the oauth2 HTTP client.
func withDoer(ctx context.Context, doer Doer) context.Context {
	if doer == nil {
		return ctx
	}

	client, ok := doer.(*http.Client)
	if !ok {
		client = &http.Client{Transport: doerTransport{doer: doer}}
	}

	return context.WithValue(ctx, oauth2.HTTPClient, &http.Client{
		Transport: answerTransport{client: boundClient(client)},
	})
}
