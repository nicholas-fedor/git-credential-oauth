// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"syscall"

	"golang.org/x/sys/windows"
)

// launch opens targetURL in the default browser with ShellExecuteW.
//
// Windows receives the URL as a value of its own, so no shell parses it. The
// browser may still open after a canceled launch returns.
//
// Parameters:
//   - ctx: cancellation and deadline for starting the browser.
//   - targetURL: URL to open.
//
// Returns:
//   - error: ctx is done, targetURL contains a NUL, or Windows could not open
//     it.
func launch(ctx context.Context, targetURL string) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("start browser: %w", err)
	}

	file, err := windows.UTF16PtrFromString(targetURL)
	if err != nil {
		return fmt.Errorf("encode browser URL: %w", err)
	}

	// ShellExecuteW cannot be interrupted, so it runs apart from the wait. The
	// buffer lets it finish when nothing is waiting for the result.
	opened := make(chan error, 1)

	go func() { opened <- shellExecute(file) }()

	select {
	case err = <-opened:
	case <-ctx.Done():
		err = ctx.Err()
	}

	if err != nil {
		return fmt.Errorf("start browser: %w", err)
	}

	return nil
}

// shellExecute opens file with its default action.
//
// It blocks until Windows has handed the file to a program.
//
// Parameters:
//   - file: NUL-terminated URL to open.
//
// Returns:
//   - error: Windows could not open the file.
func shellExecute(file *uint16) error {
	// COM is initialized per thread, so stay on one thread until it is released.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	// Some shell extensions need COM. A failure is not fatal, because
	// ShellExecuteW can open a URL without them.
	err := windows.CoInitializeEx(
		0,
		windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE,
	)
	// S_FALSE reports a thread that was already initialized. It needs the same
	// release as a success.
	if err == nil || errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		defer windows.CoUninitialize()
	}

	// A nil verb selects the default action, which opens the URL.
	err = windows.ShellExecute(0, nil, file, nil, nil, windows.SW_SHOWNORMAL)
	if err != nil {
		return fmt.Errorf("ShellExecuteW: %w", err)
	}

	return nil
}
