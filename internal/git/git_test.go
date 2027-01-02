// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package git

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
)

// TestAbsentDistinguishesAMissingKeyFromAFailure covers every exit shape.
//
// A missing key is not an error, but a broken config is. Treating a failure as
// absence would silently drop an operator's client ID or endpoint.
func TestAbsentDistinguishesAMissingKeyFromAFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err    error
		name   string
		stdout string
		want   bool
	}{
		{name: "not an exec error", err: errUnderlying, want: false},
		{name: "exit 5", err: &Error{ExitCode: ExitNotFound}, want: false},
		{name: "exit 1, silent", err: &Error{ExitCode: 1}, want: true},
		{name: "exit 1 with output", err: &Error{ExitCode: 1}, stdout: "value", want: false},
		{name: "exit 1 with an error message", err: &Error{ExitCode: 1, Stderr: "error: bad config"}, want: false},
		{name: "exit 128", err: &Error{ExitCode: 128}, want: false},
		{name: "never started", err: &Error{ExitCode: ExitNeverStarted}, want: false},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, absent(tt.err, tt.stdout), tt.name)
	}
}

// TestParseSettings covers the shapes that git config -z prints.
func TestParseSettings(t *testing.T) {
	t.Parallel()

	const (
		id     = credential.ConfigClientID
		secret = credential.ConfigClientSecret
	)

	tests := map[string]struct {
		want   map[string]string
		stdout string
	}{
		"no output":              {stdout: "", want: map[string]string{}},
		"key in lowercase":       {stdout: "credential.oauthclientid\nid\x00", want: map[string]string{id: "id"}},
		"key without a value":    {stdout: "credential.oauthclientid\x00", want: map[string]string{}},
		"empty value":            {stdout: "credential.oauthclientid\n\x00", want: map[string]string{}},
		"value with spaces":      {stdout: "credential.oauthclientid\n  id \x00", want: map[string]string{id: "id"}},
		"value with line breaks": {stdout: "credential.oauthclientid\na\nb\x00", want: map[string]string{id: "a\nb"}},
		"value that looks like another key": {
			stdout: "credential.helper\ncredential.oauthclientsecret\nx\x00credential.oauthclientid\nid\x00",
			want:   map[string]string{id: "id"},
		},
		"key that was not requested": {
			stdout: "credential.username\nme\x00credential.oauthclientsecret\ns\x00",
			want:   map[string]string{secret: "s"},
		},
	}

	for name, tt := range tests {
		assert.Equal(t, tt.want, parseSettings(tt.stdout, []string{id, secret}), name)
	}
}
