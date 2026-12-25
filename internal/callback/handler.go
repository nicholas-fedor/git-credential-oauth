// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package callback

import (
	"net/http"
	"net/url"
	"strconv"
)

const (
	// headerContentType is the response header that carries the page type.
	headerContentType = "Content-Type"

	// headerContentLength is the response header that carries the page size.
	headerContentLength = "Content-Length"

	// contentTypeHTML is the media type of every page.
	contentTypeHTML = "text/html"
)

// newCallbackHandler returns the loopback request handler.
//
// Any program or web page can send the server a request. Only a request with
// the right state is the redirect. Any other request gets a 404 and changes
// nothing.
//
// The redirect is reported after the browser has the page, because the caller
// can stop the server as soon as it has the query.
//
// Parameters:
//   - queries: buffered channel that receives the query of the first redirect.
//   - state: state of the sign-in. It must not be empty.
//   - version: application version written into the page.
//
// Returns:
//   - [http.HandlerFunc]: handler for the loopback listener.
func newCallbackHandler(
	queries chan<- url.Values,
	state string,
	version string,
) http.HandlerFunc {
	return func(resp http.ResponseWriter, req *http.Request) {
		query := req.URL.Query()

		if query.Get("state") != state {
			writePage(resp, http.StatusNotFound, renderPage(messageUnknown, version))

			return
		}

		message := messageAnswered
		if query.Get("error") != "" {
			message = messageFailed
		}

		writePage(resp, http.StatusOK, renderPage(message, version))
		sendQuery(queries, query)
	}
}

// sendQuery records a callback query without blocking the handler.
//
// The send uses a select with a default case. A full buffer means a callback
// is already waiting, so this request is dropped instead of stalling.
//
// Parameters:
//   - queries: one-slot channel owned by the server.
//   - query: parsed query from the current request.
func sendQuery(queries chan<- url.Values, query url.Values) {
	select {
	case queries <- query:
	default:
		// The one-slot buffer already holds a callback.
	}
}

// writePage sends an HTML page and returns once all of it is sent.
//
// The length is set because a response without one ends only after the handler
// returns, and a server that stops before then cuts it off.
//
// A write error is ignored because the browser connection is already failing.
//
// Parameters:
//   - resp: response writer for the request.
//   - status: HTTP status code.
//   - page: HTML document.
func writePage(resp http.ResponseWriter, status int, page []byte) {
	resp.Header().Set(headerContentType, contentTypeHTML)
	resp.Header().Set(headerContentLength, strconv.Itoa(len(page)))
	resp.WriteHeader(status)

	_, err := resp.Write(page)
	if err != nil {
		return
	}

	err = http.NewResponseController(resp).Flush()
	if err != nil {
		return
	}
}
