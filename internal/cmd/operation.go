// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"context"
	"io"
	"time"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
)

// requestWait limits how long an unknown operation waits for a credential
// request.
//
// Git writes the request as soon as the helper starts. A terminal, or a script
// whose input stays open, may never send one.
const requestWait = time.Second

// hasRequest reports whether stdin carries a credential request.
//
// It waits up to one second. A read that is still blocked then goes on in the
// background, so the caller must not read stdin afterwards.
//
// Parameters:
//   - ctx: cancellation. A canceled wait finds no request.
//   - stdin: stream that Git writes the request to.
//
// Returns:
//   - bool: true when the input names a protocol, which every request does.
func hasRequest(ctx context.Context, stdin io.Reader) bool {
	ctx, cancel := context.WithTimeout(ctx, requestWait)
	defer cancel()

	// A canceled command leaves the input unread.
	if ctx.Err() != nil {
		return false
	}

	// The buffer lets a late read finish when nothing waits for its result.
	found := make(chan bool, 1)

	go func() {
		req, err := credential.Parse(stdin)
		found <- err == nil && req.Protocol != ""
	}()

	select {
	case ok := <-found:
		// Both cases can be ready, and select then picks one at random.
		return ok && ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}
