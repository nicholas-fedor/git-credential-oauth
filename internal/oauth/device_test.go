// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// countingPrompter counts prompts and returns a fixed error.
type countingPrompter struct {
	err   error
	calls int
}

// warningLogger records the arguments of each warning.
type warningLogger struct {
	nopLogger

	args []string
}

// pollServer is a token endpoint that records each poll.
type pollServer struct {
	last      time.Time
	form      url.Values
	lost      map[int]string
	outcome   string
	refusal   string
	accepts   []string
	polls     []string
	status    int
	throttled int
	pending   int
}

// Ways for a poll to end without a complete answer.
const (
	// lossClosed closes the connection before the answer.
	lossClosed = "closed"

	// lossCut closes the connection inside the answer.
	lossCut = "cut"

	// lossSilent keeps the connection open and sends nothing.
	lossSilent = "silent"
)

// PromptDevice counts the call.
func (p *countingPrompter) PromptDevice(context.Context, string, string, string) error {
	p.calls++

	return p.err
}

// Warn records args.
func (l *warningLogger) Warn(_ context.Context, _ string, args ...any) {
	l.args = append(l.args, fmt.Sprint(args...))
}

// ServeHTTP answers a poll.
func (s *pollServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	place := clientPlace(r)

	_ = r.ParseForm()
	s.form = r.PostForm

	wait := time.Since(s.last)
	s.last = time.Now()
	s.polls = append(s.polls, place+" after "+wait.String())

	switch s.lost[len(s.polls)] {
	case lossClosed:
		panic(http.ErrAbortHandler)
	case lossCut:
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`{"access_token":`))

		return
	case lossSilent:
		<-r.Context().Done()

		return
	}

	status := http.StatusBadRequest

	var code string

	switch {
	case s.throttled > 0:
		s.throttled--

		code = "slow_down"
	case !slices.Contains(s.accepts, place):
		status = cmp.Or(s.status, status)
		code = s.refusal
	case s.pending > 0:
		s.pending--

		code = "authorization_pending"
	case s.outcome != "":
		code = s.outcome
	default:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"bearer"}`))

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
}

// pollFor polls server for a device code that was just issued.
func pollFor(
	t *testing.T,
	server *pollServer,
	cfg oauth2.Config,
	auth oauth2.DeviceAuthResponse,
) (Token, error) {
	t.Helper()

	server.last = time.Now()
	cfg.Endpoint.TokenURL = "https://git.example.com/token"

	return pollDevice(withDoer(t.Context(), httptest.NewTestServer(t, server).Client()), cfg, &auth, nopLogger{})
}

// TestAcquireDeviceRefusesAnUnsupportedForge checks nothing is sent.
//
// A forge without the device grant has no endpoint to call, so the request
// must fail before any network traffic and before the user is prompted.
func TestAcquireDeviceRefusesAnUnsupportedForge(t *testing.T) {
	t.Parallel()

	prompter := &countingPrompter{}
	acq := &ConfigAcquirer{Prompter: prompter}

	_, err := acq.acquireDevice(t.Context(), oauth2.Config{}, Input{Device: true})
	require.ErrorIs(t, err, ErrDeviceUnsupported)
	assert.Zero(t, prompter.calls)
}

// TestAcquireDeviceNeedsAPrompter fails rather than panics.
func TestAcquireDeviceNeedsAPrompter(t *testing.T) {
	t.Parallel()

	_, err := (&ConfigAcquirer{}).acquireDevice(t.Context(), oauth2.Config{
		Endpoint: oauth2.Endpoint{DeviceAuthURL: "https://git.example.com/device/code"},
	}, Input{})
	require.ErrorIs(t, err, errNilPrompter)
}

// TestAcquireDeviceReportsADeviceAuthFailure covers a forge that refuses.
func TestAcquireDeviceReportsADeviceAuthFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"device_flow_disabled"}`))
	}))
	t.Cleanup(server.Close)

	prompter := &countingPrompter{}
	acq := &ConfigAcquirer{Prompter: prompter, Doer: server.Client()}
	cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{DeviceAuthURL: server.URL}}

	_, err := acq.acquireDevice(t.Context(), cfg, Input{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "device auth")
	assert.Zero(t, prompter.calls, "the user is not prompted for a code that was never issued")
}

// TestAcquireDeviceStopsWhenThePromptFails covers a terminal that cannot be
// written to.
func TestAcquireDeviceStopsWhenThePromptFails(t *testing.T) {
	t.Parallel()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device_code":"d","user_code":"U",` +
			`"verification_uri":"https://git.example.com/device","expires_in":900,"interval":1}`))
	}))

	prompter := &countingPrompter{err: errStub}
	acq := &ConfigAcquirer{Prompter: prompter, Doer: server.Client()}
	cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{
		DeviceAuthURL: "https://git.example.com/device/code",
	}}

	_, err := acq.acquireDevice(t.Context(), cfg, Input{})
	require.ErrorIs(t, err, errStub)
	assert.Equal(t, 1, prompter.calls)
}

// TestAcquireDeviceRefusesAnUntrustedResponse checks the user never sees the
// code.
func TestAcquireDeviceRefusesAnUntrustedResponse(t *testing.T) {
	t.Parallel()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device_code":"d","user_code":"U",` +
			`"verification_uri":"https://github.com/login/device","expires_in":900,"interval":1}`))
	}))

	prompter := &countingPrompter{}
	acq := &ConfigAcquirer{Prompter: prompter, Doer: server.Client()}
	cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{
		DeviceAuthURL: "https://git.example.com/device/code",
	}}

	_, err := acq.acquireDevice(t.Context(), cfg, Input{})
	require.ErrorIs(t, err, ErrUntrustedDevice)
	assert.Zero(t, prompter.calls)
}

// TestAcquireDeviceRefusesARedirectToAnotherHost checks that trust in a
// configured server does not pass to a server it redirects to.
func TestAcquireDeviceRefusesARedirectToAnotherHost(t *testing.T) {
	t.Parallel()

	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "sso.example.com" {
			http.Redirect(w, r, "https://other.example.com/device/code", http.StatusTemporaryRedirect)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"device_code":"d","user_code":"U",` +
			`"verification_uri":"https://github.com/login/device","expires_in":900,"interval":1}`))
	}))

	prompter := &countingPrompter{err: errStub}
	acq := &ConfigAcquirer{Prompter: prompter, Doer: server.Client()}
	cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{
		DeviceAuthURL: "https://sso.example.com/device/code",
	}}

	_, err := acq.acquireDevice(t.Context(), cfg, Input{DeviceHostConfigured: true})
	require.ErrorContains(t, err, `redirect refused: "other.example.com" is not "sso.example.com"`)
	assert.Zero(t, prompter.calls)
}

// TestPollDeviceSendsOneRequestPerInterval checks when each poll is sent and
// where it has the client ID.
func TestPollDeviceSendsOneRequestPerInterval(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		wantErr string
		want    []string
		server  pollServer
	}{
		"server takes both": {
			server: pollServer{accepts: []string{placeHeader, placeBody}},
			want:   []string{"body after 5s", "body after 5s", "body after 5s"},
		},
		"server takes only a header": {
			server: pollServer{accepts: []string{placeHeader}, refusal: "invalid_client"},
			want:   []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
		},
		"server takes only a header and refuses the body with a 200": {
			server: pollServer{accepts: []string{placeHeader}, refusal: "invalid_client", status: http.StatusOK},
			want:   []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
		},
		"server slows down before it refuses the body": {
			server: pollServer{
				accepts: []string{placeHeader}, refusal: "invalid_client", status: http.StatusUnauthorized, throttled: 1,
			},
			want: []string{
				"body after 5s", "body after 10s", "header after 10s", "header after 10s", "header after 10s",
			},
		},
		"server does not know the client": {
			server:  pollServer{refusal: "invalid_client", status: http.StatusUnauthorized},
			want:    []string{"body after 5s", "header after 5s"},
			wantErr: "invalid_client",
		},
		"user declines and the status is 401": {
			server:  pollServer{refusal: "access_denied", status: http.StatusUnauthorized},
			want:    []string{"body after 5s"},
			wantErr: "access_denied",
		},
		"code expires and the status is 401": {
			server:  pollServer{refusal: "expired_token", status: http.StatusUnauthorized},
			want:    []string{"body after 5s"},
			wantErr: "expired_token",
		},
		"server knows the client in the body and then refuses it": {
			server:  pollServer{accepts: []string{placeBody}, outcome: "unauthorized_client"},
			want:    []string{"body after 5s", "body after 5s", "body after 5s"},
			wantErr: "unauthorized_client",
		},
		"connection is lost in every way": {
			server: pollServer{
				accepts: []string{placeBody},
				lost:    map[int]string{1: lossClosed, 2: lossCut, 3: lossSilent},
			},
			// The third poll takes two minutes to time out.
			want: []string{
				"body after 5s", "body after 10s", "body after 20s", "body after 2m40s", "body after 5s",
				"body after 5s",
			},
		},
		"connection is lost after a slow_down": {
			server: pollServer{accepts: []string{placeBody}, throttled: 1, lost: map[int]string{2: lossClosed}},
			want: []string{
				"body after 5s", "body after 10s", "body after 20s", "body after 10s", "body after 10s",
			},
		},
		"token is lost and the code is used up": {
			server: pollServer{
				accepts: []string{placeBody}, lost: map[int]string{3: lossClosed}, outcome: "invalid_grant",
			},
			want: []string{
				"body after 5s", "body after 5s", "body after 5s", "body after 10s",
			},
			wantErr: "an earlier request lost its connection",
		},
		"server knows the client in the header and then refuses it": {
			server: pollServer{
				accepts: []string{placeHeader}, refusal: "invalid_client", outcome: "unauthorized_client",
			},
			want:    []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
			wantErr: "unauthorized_client",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				server := tt.server
				server.pending = 2

				token, err := pollFor(t, &server, oauth2.Config{ClientID: "id"}, oauth2.DeviceAuthResponse{
					Interval: 5,
					// The expiry ends a loop that does not stop by itself.
					Expiry: time.Now().Add(5 * time.Minute),
				})
				assert.Equal(t, tt.want, server.polls)

				if tt.wantErr != "" {
					require.ErrorContains(t, err, tt.wantErr)

					return
				}

				require.NoError(t, err)
				assert.Equal(t, "access", token.AccessToken)
			})
		})
	}
}

// TestPollDeviceSendsTheGrant checks the parameters of a poll.
func TestPollDeviceSendsTheGrant(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{accepts: []string{placeBody}}

		_, err := pollFor(t, server, oauth2.Config{
			ClientID:     "id",
			ClientSecret: "secret",
			Scopes:       []string{"read", "write"},
		}, oauth2.DeviceAuthResponse{DeviceCode: "code"})
		require.NoError(t, err)

		assert.Equal(t, url.Values{
			"grant_type":    {"urn:ietf:params:oauth:grant-type:device_code"},
			"device_code":   {"code"},
			"client_id":     {"id"},
			"client_secret": {"secret"},
			"scope":         {"read write"},
		}, server.form)
	})
}

// TestPollDeviceOpensAConnectionPerPoll checks that no poll uses an idle
// connection, which the server could close at that moment.
func TestPollDeviceOpensAConnectionPerPoll(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var reused []bool

		ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) { reused = append(reused, info.Reused) },
		})
		server := httptest.NewTestServer(t, &pollServer{accepts: []string{placeBody}, pending: 2})

		_, err := pollDevice(withDoer(ctx, server.Client()), oauth2.Config{
			Endpoint: oauth2.Endpoint{TokenURL: "https://git.example.com/token"},
		}, &oauth2.DeviceAuthResponse{Interval: 5}, nopLogger{})
		require.NoError(t, err)
		assert.Equal(t, []bool{false, false, false}, reused)
	})
}

// TestPollDeviceWaits checks the wait before the first poll. The server can name
// none, or one that a duration cannot hold.
func TestPollDeviceWaits(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		want     string
		interval int64
	}{
		"named":     {interval: 7, want: "body after 7s"},
		"missing":   {interval: 0, want: "body after 5s"},
		"negative":  {interval: -1, want: "body after 5s"},
		"too large": {interval: math.MaxInt64, want: "body after 5s"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				server := &pollServer{accepts: []string{placeBody}}

				_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{Interval: tt.interval})
				require.NoError(t, err)
				assert.Equal(t, []string{tt.want}, server.polls)
			})
		})
	}
}

// TestPollDeviceEndsWhenTheCodeExpires checks that polling does not outlast the
// code.
func TestPollDeviceEndsWhenTheCodeExpires(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{accepts: []string{placeBody}, pending: 9}

		_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{
			Interval: 5,
			Expiry:   time.Now().Add(12 * time.Second),
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, []string{"body after 5s", "body after 5s"}, server.polls)
	})
}

// TestPollDeviceNamesALostConnectionWhenTheCodeExpires checks that a server out
// of reach until the end is not reported as an expired code alone.
func TestPollDeviceNamesALostConnectionWhenTheCodeExpires(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{lost: map[int]string{1: lossClosed, 2: lossClosed, 3: lossClosed}}

		_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{
			Interval: 5,
			Expiry:   time.Now().Add(time.Minute),
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, io.EOF)
		assert.Equal(t, []string{"body after 5s", "body after 10s", "body after 20s"}, server.polls)
	})
}

// TestPollDeviceNamesALostConnectionAfterASlowDown checks that a rate limit does
// not hide a token that may have been lost before it.
func TestPollDeviceNamesALostConnectionAfterASlowDown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{
			accepts:   []string{placeBody},
			lost:      map[int]string{1: lossClosed},
			throttled: 1,
			outcome:   "invalid_grant",
		}

		_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{Interval: 5})
		require.ErrorContains(t, err, "invalid_grant")
		require.ErrorContains(t, err, "an earlier request lost its connection")
		assert.Equal(t, []string{"body after 5s", "body after 10s", "body after 10s"}, server.polls)
	})
}

// TestPollDeviceLogsALostConnection checks that the cause is logged before the
// polling ends.
func TestPollDeviceLogsALostConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{accepts: []string{placeBody}, lost: map[int]string{1: lossClosed}}
		client := httptest.NewTestServer(t, server).Client()
		logged := &warningLogger{}

		_, err := pollDevice(withDoer(t.Context(), client), oauth2.Config{
			Endpoint: oauth2.Endpoint{TokenURL: "https://git.example.com/token"},
		}, &oauth2.DeviceAuthResponse{Interval: 5}, logged)
		require.NoError(t, err)
		require.Len(t, logged.args, 1)
		assert.Contains(t, logged.args[0], "EOF")
	})
}

// TestPollDeviceEndsDuringARequest checks that a request cut short by the expiry
// is not reported as a lost connection.
func TestPollDeviceEndsDuringARequest(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		server := &pollServer{lost: map[int]string{1: lossSilent}}

		_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{
			Interval: 5,
			Expiry:   time.Now().Add(time.Minute),
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.NotContains(t, err.Error(), "lost its connection")
	})
}

// TestPollDeviceEndsWithoutAnExpiry checks the limit of 15 minutes for a server
// that does not say when the code expires.
func TestPollDeviceEndsWithoutAnExpiry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		server := &pollServer{accepts: []string{placeBody}, pending: 9}

		_, err := pollFor(t, server, oauth2.Config{}, oauth2.DeviceAuthResponse{Interval: 420})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 15*time.Minute, time.Since(start))
		assert.Equal(t, []string{"body after 7m0s", "body after 7m0s"}, server.polls)
	})
}

// TestDevicePollLimitsTheWaitAfterLosses checks that a long outage does not make
// the wait outlast the code.
func TestDevicePollLimitsTheWaitAfterLosses(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		interval int64
		want     time.Duration
	}{
		"short interval":            {interval: 5, want: time.Minute},
		"interval above one minute": {interval: 90, want: 90 * time.Second},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			poll := newDevicePoll(oauth2.Config{}, &oauth2.DeviceAuthResponse{Interval: tt.interval}, nopLogger{})

			for range 10 {
				require.NoError(t, poll.adjust(t.Context(), noAnswerError{cause: io.EOF}))
			}

			assert.Equal(t, tt.want, poll.wait)
		})
	}
}

// TestConnectionLost covers the failures that polling outlasts and those that
// end it.
func TestConnectionLost(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err  error
		want bool
	}{
		"no answer":        {err: noAnswerError{cause: errStub}, want: true},
		"refused redirect": {err: errStub},
		"malformed redirect": {
			err: noAnswerError{cause: errors.New("failed to parse Location header")},
		},
		"malformed redirect from a Doer": {
			err: noAnswerError{cause: fmt.Errorf("do request: %w", &url.Error{
				Op: "Post", URL: "https://git.example.com/token",
				Err: errors.New("failed to parse Location header"),
			})},
		},
		"refused handshake from a Doer": {
			err: noAnswerError{cause: fmt.Errorf("do request: %w", errors.New("tls: unsupported version"))},
		},
		"certificate": {
			err: noAnswerError{cause: &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}},
		},
		"server with another protocol": {err: noAnswerError{cause: tls.RecordHeaderError{}}},
		"alert from the server": {
			err: noAnswerError{cause: &net.OpError{Op: "remote error", Err: errStub}},
		},
		"alert from the client": {
			err: noAnswerError{cause: &net.OpError{Op: "local error", Err: errStub}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := &url.Error{Op: "Post", URL: "https://git.example.com/token", Err: tt.err}
			assert.Equal(t, tt.want, connectionLost(err))
		})
	}
}

// TestConnectionLostRefusesARealAnswer checks the errors that net/http returns for
// a failed handshake and for a redirect to an address that is not valid.
func TestConnectionLostRefusesARealAnswer(t *testing.T) {
	t.Parallel()

	untrusted := httptest.NewUnstartedServer(http.NotFoundHandler())
	untrusted.Config.ErrorLog = log.New(io.Discard, "", 0)
	untrusted.StartTLS()
	t.Cleanup(untrusted.Close)

	plain := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(plain.Close)

	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://[")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirecting.Close)

	outdated, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = outdated.Close() })

	go func() {
		conn, err := outdated.Accept()
		if err != nil {
			return
		}

		defer func() { _ = conn.Close() }()

		// This ServerHello selects TLS 1.0, which the client refuses by itself.
		hello := append([]byte{22, 3, 1, 0, 42, 2, 0, 0, 38, 3, 1}, make([]byte, 36)...)
		_, _ = conn.Write(hello)
		_, _ = io.Copy(io.Discard, conn)
	}()

	for _, address := range []string{
		redirecting.URL,
		"https://" + outdated.Addr().String(),
		untrusted.URL,
		strings.Replace(plain.URL, "http:", "https:", 1),
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, http.NoBody)
		require.NoError(t, err)

		resp, err := answerTransport{client: &http.Client{}}.RoundTrip(req)
		if err == nil {
			_ = resp.Body.Close()
		}

		require.Error(t, err)
		assert.False(t, connectionLost(err), "%v", err)
	}
}

// TestCheckDeviceAuth covers each response that is refused.
func TestCheckDeviceAuth(t *testing.T) {
	t.Parallel()

	const (
		page     = "https://git.example.com/device"
		onGitHub = `the sign-in page is on "github.com", not "git.example.com"`
		notPlain = "the sign-in page is not a plain https URL"
	)

	tests := map[string]struct {
		auth oauth2.DeviceAuthResponse
		want string
	}{
		"address on another host": {
			auth: oauth2.DeviceAuthResponse{VerificationURI: "https://github.com/login/device"},
			want: onGitHub,
		},
		"QR code for another host": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI:         page,
				VerificationURIComplete: "https://github.com/login/device?user_code=ABCD-1234",
			},
			want: onGitHub,
		},
		"another address in the code": {
			auth: oauth2.DeviceAuthResponse{
				UserCode:        "ABCD-1234 at https://github.com/login/device, not",
				VerificationURI: page,
			},
			want: "the code may hold only letters, digits, and hyphens",
		},
		"another address in the user part": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI: "https://github.com%2Flogin%2Fdevice@git.example.com/device",
			},
			want: notPlain,
		},
		"another address after a space": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI: page + " moved to https://github.com/login/device",
			},
			want: notPlain,
		},
		"another address after a quote": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI: page + `"https://github.com/login/device"`,
			},
			want: notPlain,
		},
		"another address in angle brackets": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI: page + "?<https://github.com/login/device>",
			},
			want: notPlain,
		},
		"another address in the query": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI: page + "? moved to https://github.com/login/device",
			},
			want: notPlain,
		},
		"character outside ASCII": {
			auth: oauth2.DeviceAuthResponse{VerificationURI: page + "/\u3000github.com/login/device"},
			want: notPlain,
		},
		"cleartext address": {
			auth: oauth2.DeviceAuthResponse{VerificationURI: "http://git.example.com/device"},
			want: notPlain,
		},
		"cleartext QR code": {
			auth: oauth2.DeviceAuthResponse{
				VerificationURI:         page,
				VerificationURIComplete: "http://git.example.com/device?c=1",
			},
			want: notPlain,
		},
		"address without a host": {
			auth: oauth2.DeviceAuthResponse{VerificationURI: "https://:443/device"},
			want: notPlain,
		},
		"no address": {
			auth: oauth2.DeviceAuthResponse{},
			want: notPlain,
		},
		"address that does not parse": {
			auth: oauth2.DeviceAuthResponse{VerificationURI: "https://git.example.com:port/device"},
			want: notPlain,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := checkDeviceAuth(&tt.auth, "https://git.example.com/device/code", Input{})
			require.ErrorIs(t, err, ErrUntrustedDevice)
			assert.EqualError(t, err, ErrUntrustedDevice.Error()+": "+tt.want)
		})
	}
}

// TestCheckDeviceAuthTrustsAConfiguredHost checks the host and code limits are
// lifted. The page must still use https.
func TestCheckDeviceAuthTrustsAConfiguredHost(t *testing.T) {
	t.Parallel()

	const endpoint = "https://oauth2.googleapis.com/device/code"

	auth := &oauth2.DeviceAuthResponse{
		UserCode:        "ABCD EFGH",
		VerificationURI: "https://www.google.com/device",
	}
	require.NoError(t, checkDeviceAuth(auth, endpoint, Input{DeviceHostConfigured: true}))

	auth.VerificationURI = "http://www.google.com/device"
	require.ErrorIs(t, checkDeviceAuth(auth, endpoint, Input{DeviceHostConfigured: true}), ErrUntrustedDevice)
}
