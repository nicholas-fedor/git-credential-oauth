// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"context"
	"io"

	"github.com/nicholas-fedor/git-credential-oauth/internal/cmd/get"
	"github.com/nicholas-fedor/git-credential-oauth/internal/cmd/helper"
)

// DebugGate receives the parsed verbose flag.
//
// The composition root wires a logger before cobra has parsed anything, so the
// flag is reported back through this hook rather than read from [os.Args] a
// second time.
type DebugGate interface {
	// Set records the parsed verbose flag value.
	//
	// Parameters:
	//   - enabled: value of the verbose flag.
	Set(enabled bool)
}

// Logger records diagnostics about the command line.
type Logger interface {
	// Debug records a debug event.
	//
	// Parameters:
	//   - ctx: cancellation and request scope.
	//   - msg: static message.
	//   - args: key-value pairs.
	Debug(ctx context.Context, msg string, args ...any)
}

// Dependencies are the process inputs the command tree needs.
//
// The two service fields are contracts declared by the command packages that
// consume them, so a command package depends on the narrowest interface it can
// use and this struct only collects them.
type Dependencies struct {
	Get    get.Getter
	Helper helper.Helper
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Debug  DebugGate
	Log    Logger
	// Version is the version string the version command reports.
	Version string
}
