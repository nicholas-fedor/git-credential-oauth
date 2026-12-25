// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package callback

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// FuzzCallbackHandler checks the loopback handler on arbitrary query strings.
//
// Any local program can send the callback server a request, so its query is
// untrusted. Whatever it contains, the handler must answer with one of the fixed
// pages and must not block. It must pass on exactly the query the request
// carried, and only when the state is right.
//
// Parameters:
//   - f: fuzzing handle.
func FuzzCallbackHandler(f *testing.F) {
	f.Add("code=abc&state=xyz")
	f.Add("error=access_denied&state=xyz")
	f.Add("state=a&state=b&code=c")
	f.Add("state=xyz&state=b&code=c")
	f.Add("code=%zz")
	f.Add(";;;&&&==")
	f.Add("code=" + "a\x00b")
	f.Add("")

	f.Fuzz(func(t *testing.T, rawQuery string) {
		queries := make(chan url.Values, 1)
		handler := newCallbackHandler(queries, "xyz", "v1")

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		req.URL.RawQuery = rawQuery

		recorder := httptest.NewRecorder()
		handler(recorder, req)

		want := req.URL.Query()
		status, message := http.StatusOK, messageAnswered

		switch {
		case want.Get("state") != "xyz":
			status, message, want = http.StatusNotFound, messageUnknown, nil
		case want.Get("error") != "":
			message = messageFailed
		default:
		}

		if recorder.Code != status {
			t.Fatalf("status %d for query %q, want %d", recorder.Code, rawQuery, status)
		}

		if recorder.Body.String() != string(renderPage(message, "v1")) {
			t.Fatalf("page changed for query %q", rawQuery)
		}

		var got url.Values

		select {
		case got = <-queries:
		default:
		}

		if got.Encode() != want.Encode() {
			t.Fatalf("forwarded %v for query %q, want %v", got, rawQuery, want)
		}
	})
}
