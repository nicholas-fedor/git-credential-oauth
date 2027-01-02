// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package credential implements the git credential protocol wire format.
//
// Git writes key=value lines to a helper's standard input and reads the same
// form from its standard output. A blank line or the end of the input ends a
// request. This package parses that request and renders a response, preserving
// attributes it does not model so nothing is silently dropped.
//
// It also names the Git config keys in the credential section that configure the
// OAuth client.
package credential
