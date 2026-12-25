// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// Places where a token request can have the client ID.
const (
	// placeHeader is the Authorization header.
	placeHeader = "header"
	// placeBody is the request body.
	placeBody = "body"
)

// tokenAnswer is an answer from a token endpoint.
type tokenAnswer struct {
	body   string
	status int
}

// clientPlace returns where a token request has the client ID.
func clientPlace(r *http.Request) string {
	if _, _, found := r.BasicAuth(); found {
		return placeHeader
	}

	return placeBody
}

// TestRequestToken checks when a request is sent again, and which error the
// caller gets.
func TestRequestToken(t *testing.T) {
	t.Parallel()

	granted := tokenAnswer{status: http.StatusOK, body: `{"access_token":"access","token_type":"bearer"}`}

	tests := map[string]struct {
		wantErr string
		body    tokenAnswer
		header  tokenAnswer
		want    []string
	}{
		"server takes the body": {
			body: granted,
			want: []string{placeBody},
		},
		"client is not identified": {
			body:   tokenAnswer{status: http.StatusOK, body: `{"error":"invalid_client"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"client is not authorized": {
			body:   tokenAnswer{status: http.StatusOK, body: `{"error":"unauthorized_client"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"client ID is missing": {
			body:   tokenAnswer{status: http.StatusInternalServerError, body: `{"error":"invalid_request"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"422 without a code refuses the client": {
			body:   tokenAnswer{status: http.StatusUnprocessableEntity, body: `{"detail":"missing Authorization header"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"401 without a code refuses the client": {
			body:   tokenAnswer{status: http.StatusUnauthorized, body: "Unauthorized"},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"401 with an unknown code refuses the client": {
			body:   tokenAnswer{status: http.StatusUnauthorized, body: `{"error":"Unauthorized"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"401 with access_denied refuses the client": {
			body:   tokenAnswer{status: http.StatusUnauthorized, body: `{"error":"access_denied"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"400 without a code refuses the client": {
			body:   tokenAnswer{status: http.StatusBadRequest, body: `{"message":"missing Authorization header"}`},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"403 without a code refuses the client": {
			body:   tokenAnswer{status: http.StatusForbidden, body: "Forbidden"},
			header: granted,
			want:   []string{placeBody, placeHeader},
		},
		"client is refused in both places": {
			body: tokenAnswer{
				status: http.StatusBadRequest,
				body:   `{"error":"invalid_request","error_description":"client_secret is missing."}`,
			},
			header:  tokenAnswer{status: http.StatusUnauthorized, body: `{"error":"invalid_client"}`},
			want:    []string{placeBody, placeHeader},
			wantErr: `oauth2: "invalid_request" "client_secret is missing."`,
		},
		"grant is refused after the client": {
			body:    tokenAnswer{status: http.StatusUnauthorized, body: `{"error":"invalid_client"}`},
			header:  tokenAnswer{status: http.StatusBadRequest, body: `{"error":"invalid_grant"}`},
			want:    []string{placeBody, placeHeader},
			wantErr: `oauth2: "invalid_grant"`,
		},
		"grant is refused": {
			body:    tokenAnswer{status: http.StatusBadRequest, body: `{"error":"invalid_grant"}`},
			header:  granted,
			want:    []string{placeBody},
			wantErr: `oauth2: "invalid_grant"`,
		},
		"grant is refused with a 401": {
			body:    tokenAnswer{status: http.StatusUnauthorized, body: `{"error":"invalid_grant"}`},
			header:  granted,
			want:    []string{placeBody},
			wantErr: `oauth2: "invalid_grant"`,
		},
		"grant is not supported": {
			body:    tokenAnswer{status: http.StatusBadRequest, body: `{"error":"unsupported_grant_type"}`},
			header:  granted,
			want:    []string{placeBody},
			wantErr: `oauth2: "unsupported_grant_type"`,
		},
		"scope is refused": {
			body:    tokenAnswer{status: http.StatusBadRequest, body: `{"error":"invalid_scope"}`},
			header:  granted,
			want:    []string{placeBody},
			wantErr: `oauth2: "invalid_scope"`,
		},
		"error has a success status": {
			body:    tokenAnswer{status: http.StatusOK, body: `{"error":"bad_verification_code"}`},
			header:  granted,
			want:    []string{placeBody},
			wantErr: `oauth2: "bad_verification_code"`,
		},
		"server limits the rate": {
			body:    tokenAnswer{status: http.StatusTooManyRequests, body: "Retry later"},
			header:  granted,
			want:    []string{placeBody},
			wantErr: "429 Too Many Requests",
		},
		"server stops waiting for the request": {
			body:    tokenAnswer{status: http.StatusRequestTimeout, body: "Request Timeout"},
			header:  granted,
			want:    []string{placeBody},
			wantErr: "408 Request Timeout",
		},
		"server fails": {
			body:    tokenAnswer{status: http.StatusInternalServerError, body: "internal error"},
			header:  granted,
			want:    []string{placeBody},
			wantErr: "500 Internal Server Error",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var places []string

			server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				place := clientPlace(r)
				places = append(places, place)

				answer := tt.body
				if place == placeHeader {
					answer = tt.header
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(answer.status)
				_, _ = w.Write([]byte(answer.body))
			}))

			ctx := withDoer(t.Context(), server.Client())
			cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{TokenURL: "https://git.example.com/token"}}

			token, err := requestToken(cfg, func(cfg oauth2.Config) (*oauth2.Token, error) {
				return cfg.Exchange(ctx, "code")
			})
			assert.Equal(t, tt.want, places)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "access", token.AccessToken)
		})
	}
}

// TestTokenRequestsWaitOnce checks that a server that never answers holds a
// refresh and a code exchange for one timeout.
func TestTokenRequestsWaitOnce(t *testing.T) {
	t.Parallel()

	tests := map[string]func(ctx context.Context, cfg oauth2.Config, doer Doer) (Token, error){
		"refresh": func(ctx context.Context, cfg oauth2.Config, doer Doer) (Token, error) {
			return (&ConfigAcquirer{Doer: doer}).refresh(ctx, cfg, "refresh-1")
		},
		"code exchange": func(ctx context.Context, cfg oauth2.Config, doer Doer) (Token, error) {
			return exchangeCode(ctx, cfg, doer, "code-1", "verifier-1")
		},
	}

	for name, send := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				server := httptest.NewTestServer(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					_ = r.ParseForm()

					<-r.Context().Done()
				}))

				start := time.Now()

				_, err := send(t.Context(), oauth2.Config{
					Endpoint: oauth2.Endpoint{TokenURL: "https://git.example.com/token"},
				}, server.Client())
				require.ErrorIs(t, err, context.DeadlineExceeded)
				assert.Equal(t, requestTimeout, time.Since(start))
			})
		})
	}
}
