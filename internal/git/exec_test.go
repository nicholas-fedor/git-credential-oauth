// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package git

import (
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCommandLeavesOutGitConfig checks Git gets every variable but GIT_CONFIG.
//
// GIT_CONFIG_GLOBAL and GIT_CONFIG_NOSYSTEM select the files that Git reads, so
// they have to reach it.
func TestCommandLeavesOutGitConfig(t *testing.T) {
	tests := map[string]bool{
		"GIT_CONFIG":          false,
		"Git_Config":          false,
		"GIT_CONFIG_GLOBAL":   true,
		"GIT_CONFIG_NOSYSTEM": true,
		"HOME":                true,
	}

	for name, kept := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "value")

			cmd := command(t.Context(), "/bin/true", nil)

			assert.Equal(t, kept, slices.Contains(cmd.Env, name+"=value"))
		})
	}
}

// TestExitCodeOfAProcessThatNeverRan covers a missing binary.
func TestExitCodeOfAProcessThatNeverRan(t *testing.T) {
	t.Parallel()

	assert.Equal(t, ExitNeverStarted, exitCode(nil))
}

// TestInvokeReportsAMissingBinary keeps the cause and the never-started code.
func TestInvokeReportsAMissingBinary(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "no-such-git")

	_, err := invoke(t.Context(), missing, []string{"version"})

	gitErr, ok := errors.AsType[*Error](err)
	require.True(t, ok, "error %v", err)
	assert.Equal(t, ExitNeverStarted, gitErr.ExitCode)
	assert.Equal(t, []string{"version"}, gitErr.Args)

	// Unix reports a missing absolute path as a missing file. Windows looks for
	// an executable extension first and reports it as not found instead.
	assert.True(t,
		errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound),
		"cause %v", err)
}

// TestInvokeCapturesOutputAndExitStatus runs the real git binary.
func TestInvokeCapturesOutputAndExitStatus(t *testing.T) {
	t.Parallel()

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}

	stdout, err := invoke(t.Context(), gitPath, []string{"version"})
	require.NoError(t, err)
	assert.Contains(t, stdout, "git version")

	_, err = invoke(t.Context(), gitPath, []string{"no-such-subcommand"})

	gitErr, ok := errors.AsType[*Error](err)
	require.True(t, ok, "error %v", err)
	assert.Positive(t, gitErr.ExitCode)
	assert.NotEmpty(t, gitErr.Stderr)
}
