// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"fmt"
	"iter"
	"strings"
)

const (
	// realmGitLab is the WWW-Authenticate realm for GitLab.
	realmGitLab = "GitLab"
	// realmGitea is the WWW-Authenticate realm for Gitea.
	realmGitea = "Gitea"
	// realmForgejo is the WWW-Authenticate realm for Forgejo.
	realmForgejo = "Forgejo"
	// realmGitHub is the WWW-Authenticate realm for GitHub.
	realmGitHub = "GitHub"
	// paramRealm is the challenge parameter that carries the realm.
	paramRealm = "realm"
	// paramSepChars separates unquoted challenge parameters.
	paramSepChars = " \t,"
	// nameTerminators ends a scheme or a challenge parameter name.
	nameTerminators = "=" + paramSepChars
	// tokenTerminators ends an unquoted challenge parameter value.
	tokenTerminators = ",\r\n \t"
)

// ParseChallenge extracts the realm parameter from a WWW-Authenticate header.
//
// Quoted and unquoted values are accepted. Challenges can be separated by
// newlines or commas, and all of them are scanned. A comma inside quotes is not
// a separator. A known forge realm wins over an earlier unknown realm. A header
// whose only realm is NotGitLab returns NotGitLab, so callers must compare the
// value exactly.
//
// Parameters:
//   - header: raw WWW-Authenticate value, possibly with several challenges.
//
// Returns:
//   - realm: extracted realm value, without surrounding quotes.
//   - ok: true when a realm parameter was present.
func ParseChallenge(header string) (string, bool) {
	// Prefer a known forge realm when several challenges are present.
	// Otherwise return the first realm, including values such as NotGitLab.
	var first string

	found := false

	for line := range strings.SplitSeq(header, "\n") {
		for realm := range realmsInLine(line) {
			if realmKind(realm) != KindUnknown {
				return realm, true
			}

			if !found {
				first = realm
				found = true
			}
		}
	}

	return first, found
}

// realmsInLine yields the realm of each challenge on one header line.
//
// RFC 9110 section 11.6.1 separates challenges with the same comma as their
// parameters. A word with no '=' after it is a scheme, and is skipped. The scan
// stops at the first malformed parameter.
//
// Parameters:
//   - line: header text without a line feed.
//
// Returns:
//   - [iter.Seq]: realm values in order, without surrounding quotes.
func realmsInLine(line string) iter.Seq[string] {
	return func(yield func(string) bool) {
		rest := line

		for {
			rest = strings.TrimLeft(rest, paramSepChars)

			end := strings.IndexAny(rest, nameTerminators)
			if end <= 0 {
				return
			}

			name := rest[:end]

			rest = strings.TrimLeft(rest[end:], " \t")

			input, isParam := strings.CutPrefix(rest, "=")
			if !isParam {
				continue
			}

			value, afterValue, ok := cutParamValue(input)
			if !ok {
				return
			}

			if strings.EqualFold(name, paramRealm) && !yield(value) {
				return
			}

			rest = afterValue
		}
	}
}

// cutParamValue reads a quoted or token auth-param value.
//
// A leading quote selects the quoted-string reader. Otherwise the value ends at
// the first token terminator, which includes a bare carriage return or line
// feed, so an unquoted parameter cannot carry one out either.
//
// Parameters:
//   - input: text after '='.
//
// Returns:
//   - value: decoded parameter value.
//   - rest: unconsumed text.
//   - ok: true when a value was read, including an empty value.
//
//nolint:nonamedreturns // Same-type returns need names.
func cutParamValue(input string) (value, rest string, ok bool) {
	input = strings.TrimLeft(input, " \t")
	if input == "" {
		return "", "", true
	}

	if input[0] == '"' {
		return cutQuoted(input[1:])
	}

	end := 0
	for end < len(input) &&
		!strings.ContainsRune(tokenTerminators, rune(input[end])) {
		end++
	}

	return input[:end], input[end:], true
}

// forbiddenRealmByte reports whether char may not appear inside a realm.
//
// A carriage return or line feed is rejected. A realm carrying either would
// let a header value forge a second transcript line, so a challenge holding
// one has no usable realm.
//
// Parameters:
//   - char: byte read from a quoted string, escaped or literal.
//
// Returns:
//   - bool: true for a carriage return or line feed.
func forbiddenRealmByte(char byte) bool {
	return char == '\r' || char == '\n'
}

// cutQuoted reads a quoted-string, honoring backslash escapes.
//
// The opening quote has already been consumed. An unclosed quote fails. A
// carriage return or line feed fails, escaped or not.
//
// Parameters:
//   - input: text inside and after the opening quote.
//
// Returns:
//   - value: decoded quoted string.
//   - rest: text after the closing quote.
//   - ok: true when a closing quote was found and no forbidden byte was read.
//
//nolint:nonamedreturns // Same-type returns need names.
func cutQuoted(input string) (value, rest string, ok bool) {
	var builder strings.Builder

	for index := 0; index < len(input); index++ {
		char := input[index]
		if char == '\\' {
			if index+1 >= len(input) {
				return "", "", false
			}

			escaped := input[index+1]
			if forbiddenRealmByte(escaped) {
				return "", "", false
			}

			err := writeQuotedByte(&builder, escaped)
			if err != nil {
				return "", "", false
			}

			index++

			continue
		}

		if char == '"' {
			return builder.String(), input[index+1:], true
		}

		if forbiddenRealmByte(char) {
			return "", "", false
		}

		err := writeQuotedByte(&builder, char)
		if err != nil {
			return "", "", false
		}
	}

	return "", "", false
}

// writeQuotedByte appends char to builder.
//
// [strings.Builder.WriteByte] is documented to return nil. The error is still
// checked and returned.
//
// Parameters:
//   - builder: destination for the decoded byte.
//   - char: byte to append.
//
// Returns:
//   - error: non-nil when the write fails.
func writeQuotedByte(builder *strings.Builder, char byte) error {
	err := builder.WriteByte(char)
	if err != nil {
		return fmt.Errorf("write quoted byte: %w", err)
	}

	return nil
}
