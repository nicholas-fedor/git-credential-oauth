// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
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

// countingPrompter counts prompts and returns a fixed error.
type countingPrompter struct {
	err   error
	calls int
}

// pollServer is an authorization server whose user approves after two polls.
type pollServer struct {
	// last is the time of the newest token request.
	last time.Time

	// refusal is the error code for a poll without the client ID in an accepted
	// place. When it is empty, the server answers with only a 401 status.
	refusal string

	// accepts are the places where the server looks for the client ID.
	accepts []string

	// polls has the place and the wait of every token request.
	polls []string

	// pending is the number of polls left until the approval.
	pending int
}

// PromptDevice counts the call.
func (p *countingPrompter) PromptDevice(context.Context, string, string, string) error {
	p.calls++

	return p.err
}

// ServeHTTP issues a device code and answers polls for its token.
//
// A poll less than 5 seconds after the one before it gets slow_down.
func (s *pollServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.URL.Path == "/device/code" {
		s.last = time.Now()
		_, _ = w.Write([]byte(`{"device_code":"d","user_code":"U",` +
			`"verification_uri":"https://git.example.com/device","expires_in":900,"interval":5}`))

		return
	}

	place := placeBody
	if _, _, found := r.BasicAuth(); found {
		place = placeHeader
	}

	wait := time.Since(s.last)
	s.last = time.Now()
	s.polls = append(s.polls, place+" after "+wait.String())

	accepted := slices.Contains(s.accepts, place)

	var code string

	switch {
	case !accepted && s.refusal == "":
		w.WriteHeader(http.StatusUnauthorized)

		return
	case !accepted:
		code = s.refusal
	case wait < 5*time.Second:
		code = "slow_down"
	case s.pending > 0:
		s.pending--

		code = "authorization_pending"
	default:
		_, _ = w.Write([]byte(`{"access_token":"access","token_type":"bearer"}`))

		return
	}

	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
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

// TestAcquireDevicePollsOncePerInterval checks when each poll is sent and where
// it has the client ID.
func TestAcquireDevicePollsOncePerInterval(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		wantErr string
		refusal string
		accepts []string
		want    []string
		style   oauth2.AuthStyle
	}{
		"server takes both": {
			accepts: []string{placeHeader, placeBody},
			want:    []string{"body after 5s", "body after 5s", "body after 5s"},
		},
		"server takes only a header": {
			accepts: []string{placeHeader},
			refusal: "invalid_client",
			want:    []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
		},
		"server takes only a header and names another error": {
			accepts: []string{placeHeader},
			refusal: "unauthorized_client",
			want:    []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
		},
		"server takes only a header and names no error": {
			accepts: []string{placeHeader},
			want:    []string{"body after 5s", "header after 5s", "header after 5s", "header after 5s"},
		},
		"server does not know the client": {
			refusal: "invalid_client",
			want:    []string{"body after 5s", "header after 5s"},
			wantErr: "invalid_client",
		},
		"user declines": {
			refusal: "access_denied",
			want:    []string{"body after 5s"},
			wantErr: "access_denied",
		},
		"set to the header": {
			style:   oauth2.AuthStyleInHeader,
			accepts: []string{placeHeader, placeBody},
			want:    []string{"header after 5s", "header after 5s", "header after 5s"},
		},
		"set to the body": {
			style:   oauth2.AuthStyleInParams,
			accepts: []string{placeHeader},
			refusal: "invalid_client",
			want:    []string{"body after 5s"},
			wantErr: "invalid_client",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				handler := &pollServer{accepts: tt.accepts, refusal: tt.refusal, pending: 2}
				server := httptest.NewTestServer(t, handler)
				acq := &ConfigAcquirer{Prompter: &countingPrompter{}, Doer: server.Client()}
				cfg := oauth2.Config{ClientID: "id", Endpoint: oauth2.Endpoint{
					DeviceAuthURL: "https://git.example.com/device/code",
					TokenURL:      "https://git.example.com/token",
					AuthStyle:     tt.style,
				}}

				token, err := acq.acquireDevice(t.Context(), cfg, Input{})
				assert.Equal(t, tt.want, handler.polls)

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
