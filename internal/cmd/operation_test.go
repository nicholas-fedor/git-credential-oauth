// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cancelingReader cancels a context as its request is read.
type cancelingReader struct {
	io.Reader

	cancel context.CancelFunc
}

// Read cancels the context, then reads the request.
func (reader cancelingReader) Read(buffer []byte) (int, error) {
	reader.cancel()

	return reader.Reader.Read(buffer)
}

// TestHasRequest checks what counts as a credential request.
func TestHasRequest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		stdin io.Reader
		name  string
		want  bool
	}{
		{name: "request", stdin: strings.NewReader("protocol=https\nhost=example.com\n\n"), want: true},
		{name: "request as a URL", stdin: strings.NewReader("url=https://example.com\n\n"), want: true},
		{name: "no input", stdin: strings.NewReader(""), want: false},
		{name: "other text", stdin: strings.NewReader("yes\n"), want: false},
		{name: "failed read", stdin: iotest.ErrReader(io.ErrUnexpectedEOF), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, hasRequest(t.Context(), tt.stdin))
		})
	}
}

// TestHasRequestStopsWaiting checks an input that stays open does not hang the
// command.
func TestHasRequestStopsWaiting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stdin, open := io.Pipe()
		start := time.Now()

		assert.False(t, hasRequest(t.Context(), stdin))
		assert.Equal(t, time.Second, time.Since(start))

		// The bubble ends only after the blocked read does.
		require.NoError(t, open.Close())
	})
}

// TestHasRequestStopsWhenCanceled checks Ctrl-C ends the wait.
func TestHasRequestStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stdin, open := io.Pipe()
		start := time.Now()

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Millisecond, cancel)

		assert.False(t, hasRequest(ctx, stdin))
		assert.Equal(t, time.Millisecond, time.Since(start))

		// The bubble ends only after the blocked read does.
		require.NoError(t, open.Close())
	})
}

// TestHasRequestWhenAlreadyCanceled checks a canceled command does not read a
// request that is ready.
func TestHasRequestWhenAlreadyCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	stdin := strings.NewReader("protocol=https\n\n")

	assert.False(t, hasRequest(ctx, stdin))
	assert.Equal(t, int(stdin.Size()), stdin.Len())
}

// TestHasRequestWhenCanceledDuringTheRead checks a request does not count when
// the command is canceled as it arrives.
func TestHasRequestWhenCanceledDuringTheRead(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	stdin := cancelingReader{Reader: strings.NewReader("protocol=https\n\n"), cancel: cancel}

	assert.False(t, hasRequest(ctx, stdin))
}

// TestHasRequestWithAnOpenPipe checks a complete request counts at once while
// the sender keeps the pipe open.
func TestHasRequestWithAnOpenPipe(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		stdin, open := io.Pipe()
		start := time.Now()

		go func() {
			_, _ = io.WriteString(open, "protocol=https\nhost=example.com\n\n")
		}()

		assert.True(t, hasRequest(t.Context(), stdin))
		assert.Zero(t, time.Since(start))
	})
}
