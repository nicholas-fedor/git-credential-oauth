// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package callback

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingWriter is a response writer whose body writes fail.
type failingWriter struct {
	header http.Header
}

func (w *failingWriter) Header() http.Header       { return w.header }
func (w *failingWriter) WriteHeader(int)           {}
func (w *failingWriter) Write([]byte) (int, error) { return 0, errWriteFailed }

var errWriteFailed = errors.New("write failed")

// flushRecorder is a response recorder that runs a function on each flush.
type flushRecorder struct {
	*httptest.ResponseRecorder

	onFlush func()
}

func (r *flushRecorder) Flush() {
	r.onFlush()
	r.ResponseRecorder.Flush()
}

// TestHandlerAnswersEachRequest covers what a request gets and what the caller
// gets from it.
func TestHandlerAnswersEachRequest(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		want       url.Values
		target     string
		message    string
		wantStatus int
	}{
		"a code": {
			target:     "/cb?code=c&state=s",
			wantStatus: http.StatusOK,
			message:    messageAnswered,
			want:       url.Values{"code": {"c"}, "state": {"s"}},
		},
		"an error": {
			target:     "/?error=access_denied&state=s",
			wantStatus: http.StatusOK,
			message:    messageFailed,
			want:       url.Values{"error": {"access_denied"}, "state": {"s"}},
		},
		"no query": {
			target:     "/favicon.ico",
			wantStatus: http.StatusNotFound,
			message:    messageUnknown,
		},
		"no state": {
			target:     "/?code=c",
			wantStatus: http.StatusNotFound,
			message:    messageUnknown,
		},
		"another state": {
			target:     "/?code=c&state=other",
			wantStatus: http.StatusNotFound,
			message:    messageUnknown,
		},
		"an error with another state": {
			target:     "/?error=access_denied&state=other",
			wantStatus: http.StatusNotFound,
			message:    messageUnknown,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			queries := make(chan url.Values, 1)
			recorder := httptest.NewRecorder()

			newCallbackHandler(queries, "s", "v1")(
				recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil),
			)

			assert.Equal(t, tt.wantStatus, recorder.Code)
			assert.Equal(t, "text/html", recorder.Header().Get("Content-Type"))
			assert.Equal(t, string(renderPage(tt.message, "v1")), recorder.Body.String())

			if tt.want == nil {
				assert.Empty(t, queries)

				return
			}

			require.Len(t, queries, 1)
			assert.Equal(t, tt.want, <-queries)
		})
	}
}

// TestHandlerSendsThePageFirst checks the caller learns of the redirect only
// after the page is sent, because it can stop the server at that moment.
func TestHandlerSendsThePageFirst(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 1)
	recorder := &flushRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		onFlush:          func() { assert.Empty(t, queries) },
	}

	newCallbackHandler(queries, "s", "v1")(
		recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?state=s", nil),
	)

	assert.True(t, recorder.Flushed)
	assert.Equal(
		t, strconv.Itoa(recorder.Body.Len()), recorder.Header().Get("Content-Length"),
		"the browser knows where the page ends",
	)
	assert.Len(t, queries, 1)
}

// TestHandlerKeepsOnlyTheFirstRedirect checks a second request cannot replace it.
//
// A later request, such as a browser retry, gets a page and nothing else, even
// after the grant took the first redirect.
func TestHandlerKeepsOnlyTheFirstRedirect(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 1)
	handler := newCallbackHandler(queries, "s", "v1")

	send := func(code, message string) {
		recorder := httptest.NewRecorder()
		handler(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?state=s&code="+code, nil))
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, string(renderPage(message, "v1")), recorder.Body.String())
	}

	send("first", messageAnswered)
	assert.Equal(t, "first", (<-queries).Get("code"))

	send("second", messageRepeated)
	assert.Empty(t, queries)
}

// TestHandlerReportsTheRedirectThatCameFirst checks a redirect that is answered
// while the page of an earlier one is still being sent does not replace it.
func TestHandlerReportsTheRedirectThatCameFirst(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 1)
	handler := newCallbackHandler(queries, "s", "v1")

	earlier := &flushRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		onFlush: func() {
			later := httptest.NewRecorder()
			handler(later, httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, "/?error=access_denied&state=s", nil,
			))

			assert.Equal(t, http.StatusOK, later.Code)
			assert.Equal(t, string(renderPage(messageRepeated, "v1")), later.Body.String())
			assert.Empty(t, queries)
		},
	}

	handler(earlier, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?code=c&state=s", nil))

	assert.Equal(t, string(renderPage(messageAnswered, "v1")), earlier.Body.String())
	require.Len(t, queries, 1)
	assert.Equal(t, "c", (<-queries).Get("code"))
}

// TestHandlerToleratesAFailedWrite covers a browser that hung up.
func TestHandlerToleratesAFailedWrite(t *testing.T) {
	t.Parallel()

	queries := make(chan url.Values, 1)
	writer := &failingWriter{header: http.Header{}}

	newCallbackHandler(queries, "s", "v1")(
		writer, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?state=s", nil),
	)

	assert.Len(t, queries, 1, "the redirect still counts")
}
