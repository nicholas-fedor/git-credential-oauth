// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package browser opens a web page in the user's browser.
//
// The browser is only needed for the authorization code grant: the device
// grant prints a URL for the user to open, and a refresh needs no browser at
// all. The operating system picks the browser, so this package holds no
// browser state.
//
// The page address can come from a server the user has not vetted. Only https
// addresses are opened, and they are never passed through a shell.
package browser
