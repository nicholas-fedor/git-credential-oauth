// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browser

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"

	"golang.org/x/sys/windows"
)

// launch opens targetURL in the default browser with ShellExecuteW.
//
// Windows receives the URL as a value of its own, so no shell parses it.
//
// Parameters:
//   - targetURL: URL to open.
//
// Returns:
//   - error: targetURL contains a NUL, or Windows could not open it.
func launch(targetURL string) error {
	file, err := windows.UTF16PtrFromString(targetURL)
	if err != nil {
		return fmt.Errorf("encode browser URL: %w", err)
	}

	err = shellExecute(file)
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
