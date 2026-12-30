// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpsurl decides what counts as an https address, and when two hosts
// are the same https server.
//
// A code, a client secret and a token are only ever sent to such an address. RFC
// 9700 section 2.6 forbids sending an authorization response over an unencrypted
// connection, and Git sends the token to the remote. The loopback redirect is the
// one exception, which RFC 8252 section 7.3 allows. It is built locally and is not
// checked here.
package httpsurl
