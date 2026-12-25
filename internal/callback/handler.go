// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package callback

import (
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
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
// The first redirect is the only one reported. It is chosen before its page is
// sent, so a later one with a faster connection cannot take its place. It is
// reported after the page is sent, because the caller can stop the server as
// soon as it has the query.
//
// Parameters:
//   - queries: channel that receives the query of the first redirect. It needs
//     one free slot, so the handler never blocks.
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
	var claimed atomic.Bool

	return func(resp http.ResponseWriter, req *http.Request) {
		query := req.URL.Query()

		if query.Get("state") != state {
			writePage(resp, http.StatusNotFound, renderPage(messageUnknown, version))

			return
		}

		if !claimed.CompareAndSwap(false, true) {
			writePage(resp, http.StatusOK, renderPage(messageRepeated, version))

			return
		}

		message := messageAnswered
		if query.Get("error") != "" {
			message = messageFailed
		}

		writePage(resp, http.StatusOK, renderPage(message, version))

		queries <- query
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
