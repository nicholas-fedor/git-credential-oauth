// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package git

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// envConfig names the variable that makes git config use another file.
const envConfig = "GIT_CONFIG"

// command builds a git process that has not been started.
//
// The caller attaches output streams before starting the process.
//
// Git gets the environment of this process without GIT_CONFIG. When that variable
// is set, git config uses only the file it names. It then ignores -c and refuses
// --global. Other Git commands do not read the variable.
//
// See https://git-scm.com/docs/git-config#Documentation/git-config.txt-GITCONFIG.
//
// Parameters:
//   - ctx: cancellation context for the process.
//   - gitPath: git binary path. An empty path fails before start.
//   - args: git arguments, excluding the binary path.
//
// Returns:
//   - *[exec.Cmd]: configured command that has not been started.
func command(ctx context.Context, gitPath string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, gitPath, args...)

	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")

		// Windows ignores the case of a variable name.
		return strings.EqualFold(name, envConfig)
	})

	return cmd
}

// invoke runs git and captures both output streams.
//
// A nil error means git exited zero. Failure before start is an Error with
// ExitNeverStarted. ProcessState is never dereferenced when it is nil.
//
// Parameters:
//   - ctx: cancellation context for the process.
//   - gitPath: git binary path.
//   - args: git arguments, excluding the binary path.
//
// Returns:
//   - string: captured standard output, which may be empty.
//   - error: an [Error] when git does not start or exits non-zero, or nil.
func invoke(
	ctx context.Context,
	gitPath string,
	args []string,
) (string, error) {
	cmd := command(ctx, gitPath, args)

	var stdout, stderr bytes.Buffer

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return stdout.String(), commandError(
			args, stderr.String(), cmd.ProcessState, err,
		)
	}

	return stdout.String(), nil
}

// commandError records a git failure without touching a nil process state.
//
// Parameters:
//   - args: git arguments, excluding the binary path.
//   - stderr: captured standard error.
//   - state: process state, or nil when the process did not start.
//   - err: error returned by the exec package.
//
// Returns:
//   - *[Error]: non-nil failure describing the invocation.
func commandError(
	args []string,
	stderr string,
	state *os.ProcessState,
	err error,
) *Error {
	return &Error{
		Args:     slices.Clone(args),
		ExitCode: exitCode(state),
		Stderr:   stderr,
		Err:      err,
	}
}

// exitCode returns the process exit code.
//
// A nil state means the process never started. ExitCode is not called on
// a nil state.
//
// Parameters:
//   - state: process state, or nil when the process did not start.
//
// Returns:
//   - int: ExitNeverStarted, or the process exit code.
func exitCode(state *os.ProcessState) int {
	if state == nil {
		return ExitNeverStarted
	}

	return state.ExitCode()
}
