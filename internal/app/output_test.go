// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errOutput = errors.New("output closed")

// TestStdStreamsKeepsTheProtocolOnStdout checks the stream split.
//
// Git reads the credential from standard output, so diagnostics must go to
// standard error or they would corrupt it.
func TestStdStreamsKeepsTheProtocolOnStdout(t *testing.T) {
	t.Parallel()

	out := stdStreams()

	assert.Equal(t, os.Stdin, out.In)
	assert.Equal(t, os.Stdout, out.Protocol)
	assert.Equal(t, os.Stderr, out.Diag)
}

// TestWriteStringReplacesControlCharacters checks a server cannot control the
// terminal through an error or a device code.
func TestWriteStringReplacesControlCharacters(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		text string
		want string
	}{
		"plain text":         {text: "Code: é 日本\n\tnext\n", want: "Code: é 日本\n\tnext\n"},
		"escape sequence":    {text: "a\x1b[31mb\x1b]0;title\a", want: "a�[31mb�]0;title�"},
		"overwritten line":   {text: "real\rfake\b", want: "real�fake�"},
		"8-bit control":      {text: "a\u009b31m\x9b", want: "a�31m�"},
		"reversed direction": {text: "https://example.com/\u202egpj.exe", want: "https://example.com/�gpj.exe"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var buffer bytes.Buffer

			require.NoError(t, writeString(&buffer, tt.text))
			assert.Equal(t, tt.want, buffer.String())
		})
	}
}

// TestWriteStringWrapsAFailure checks the cause is kept.
func TestWriteStringWrapsAFailure(t *testing.T) {
	t.Parallel()

	err := writeString(errDiagWriter{err: errOutput}, "hello")
	require.ErrorIs(t, err, errOutput)
	require.ErrorIs(t, err, errWriteDiagnostic)
}
