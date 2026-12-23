// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package browser

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
)

// launch opens targetURL with the platform's opener command and waits for the
// command to exit.
//
// Parameters:
//   - ctx: cancellation and deadline for the command.
//   - targetURL: URL to open.
//
// Returns:
//   - error: the command is not on PATH ([ErrNoBrowser]), ctx is done, or the
//     command failed.
func launch(ctx context.Context, targetURL string) error {
	name := commandName(runtime.GOOS)

	cmd := exec.CommandContext(ctx, name, targetURL)
	if cmd.Err != nil {
		return fmt.Errorf("%w: %w", ErrNoBrowser, cmd.Err)
	}

	err := cmd.Run()
	if err != nil {
		// A command killed by ctx reports only the signal that ended it.
		if ctx.Err() != nil {
			err = ctx.Err()
		}

		return fmt.Errorf("run %s: %w", name, err)
	}

	return nil
}

// commandName returns the command that opens a URL on goos.
//
// Parameters:
//   - goos: operating system name, such as linux or darwin.
//
// Returns:
//   - string: open on macOS, and xdg-open everywhere else.
func commandName(goos string) string {
	if goos == "darwin" {
		return "open"
	}

	return "xdg-open"
}
