// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package callback

import (
	"fmt"
	"html"
)

// projectURL is the repository the page credits.
//
// The page is served from a loopback listener during an authorization, so the
// link is the only place the user can find where the tool came from.
const projectURL = "https://github.com/nicholas-fedor/" +
	"git-credential-oauth"

// projectName is the short name shown as the link text.
const projectName = "git-credential-oauth"

// What a page tells the user.
const (
	// messageAnswered is shown when the redirect names no error. The sign-in can
	// still fail, because the token is requested after the page is sent.
	messageAnswered = "Your Git host has answered. " +
		"You may close this page and return to Git."

	// messageFailed is shown when the redirect names an error.
	messageFailed = "The sign-in failed. " +
		"You may close this page and return to Git for the reason."

	// messageRepeated is shown for every redirect after the first. It names no
	// outcome, because only the first one decides that.
	messageRepeated = "Git already has an answer for this sign-in. " +
		"You may close this page and return to Git."

	// messageUnknown is shown for a request that is not the redirect.
	messageUnknown = "This is not the sign-in that Git is waiting for. " +
		"If Git just opened this page, press Ctrl-C in the terminal and try again."
)

// pageTemplate is the HTML document. It takes a message and a version.
const pageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
	<title>Git authentication</title>
	<meta name="color-scheme" content="light dark" />
</head>
<body>
<p>%s</p>
<p style="font-style: italic">&mdash;<a href="` + projectURL + `">` +
	projectName + `</a> %s</p>
</body>
</html>
`

// renderPage renders a page with a link to the repository.
//
// Parameters:
//   - message: what to tell the user. It is not escaped, so it must be one of
//     the messages of this package and never text from a request.
//   - version: application version copied from [Factory.Version].
//
// Returns:
//   - []byte: HTML document.
func renderPage(message, version string) []byte {
	return fmt.Appendf(nil, pageTemplate, message, html.EscapeString(version))
}
