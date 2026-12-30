// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !windows

package browser

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
)

// launch opens targetURL with the platform's opener command and waits for the
// command to exit.
//
// The command can be the browser itself, so nothing here ends it. It runs in its own
// session, so Ctrl-C in the terminal does not reach it. A command that needs the
// terminal fails there. In a background process group it would stop and never exit.
//
// Parameters:
//   - targetURL: URL to open.
//
// Returns:
//   - error: the command is not on PATH ([ErrNoBrowser]) or it failed.
func launch(targetURL string) error {
	name := commandName(runtime.GOOS)

	cmd := exec.CommandContext(context.Background(), name, targetURL)
	if cmd.Err != nil {
		return fmt.Errorf("%w: %w", ErrNoBrowser, cmd.Err)
	}

	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setsid = true

	err := cmd.Run()
	if err != nil {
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
