// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
	"github.com/nicholas-fedor/git-credential-oauth/internal/git"
)

const (
	exampleHost = "https://example.com"
	exampleID   = "test-client-id"
)

// TestReaderGet checks one lookup returns every key that has a value.
//
// The most specific URL wins, and the key is returned as it was requested.
func TestReaderGet(t *testing.T) {
	reader := git.New(isolatedGit(t, exampleConfig()+`[credential]
	oauthClientId = other-id
	oauthClientSecret
	oauthScopes = "a\nb"
	oauthAuthURL =
	oauthTokenURL = "  /token  "
	helper = store
`))

	values, err := reader.Get(t.Context(), exampleHost, []string{
		credential.ConfigClientID,
		credential.ConfigClientSecret,
		credential.ConfigScopes,
		credential.ConfigAuthURL,
		credential.ConfigTokenURL,
		credential.ConfigRedirectURL,
	})
	require.NoError(t, err)
	require.Equal(t, map[string]string{
		credential.ConfigClientID: exampleID,
		credential.ConfigScopes:   "a\nb",
		credential.ConfigTokenURL: "/token",
	}, values)
}

// TestReaderGetWithoutSettings checks a config without the section is not a
// failure.
func TestReaderGetWithoutSettings(t *testing.T) {
	reader := git.New(isolatedGit(t, ""))

	values, err := reader.Get(t.Context(), exampleHost, []string{credential.ConfigClientID})
	require.NoError(t, err)
	require.Empty(t, values)
}

// TestReaderGetScoped checks only a scoped key supplies the value.
//
// A scoped key counts even when the unscoped key has the same value or comes
// later in the file.
func TestReaderGetScoped(t *testing.T) {
	const (
		tokenURL = "https://sso.example.com/token"
		setting  = "\n\toauthTokenURL = " + tokenURL + "\n"
		unscoped = "[credential]" + setting
		scoped   = `[credential "` + exampleHost + `"]` + setting
		wildcard = `[credential "https://*.com"]` + setting
		other    = `[credential "https://other.example"]` + setting
	)

	tests := map[string]struct {
		body string
		want string
	}{
		"unset":                 {body: "", want: ""},
		"unscoped":              {body: unscoped, want: ""},
		"scoped":                {body: scoped, want: tokenURL},
		"scoped, then unscoped": {body: scoped + unscoped, want: tokenURL},
		"unscoped, then scoped": {body: unscoped + scoped, want: tokenURL},
		"wildcard":              {body: wildcard, want: tokenURL},
		"another host":          {body: unscoped + other, want: ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			reader := git.New(isolatedGit(t, tt.body))

			got, err := reader.GetScoped(t.Context(), exampleHost, []string{credential.ConfigTokenURL})
			require.NoError(t, err)
			require.Equal(t, tt.want, got[credential.ConfigTokenURL])
		})
	}
}

// TestReaderGetScopedCoversEveryKey checks each requested key is judged by its
// own scope.
func TestReaderGetScopedCoversEveryKey(t *testing.T) {
	reader := git.New(isolatedGit(t, exampleConfig()+`[credential]
	oauthClientId = other-id
	oauthClientSecret = secret
	oauthTokenURL = /token
`))

	values, err := reader.GetScoped(t.Context(), exampleHost, []string{
		credential.ConfigClientID,
		credential.ConfigClientSecret,
		credential.ConfigTokenURL,
	})
	require.NoError(t, err)
	require.Equal(t, map[string]string{credential.ConfigClientID: exampleID}, values)
}

// TestReaderGetScopedSeesTheEnvironment checks an unscoped key set outside the
// config files.
func TestReaderGetScopedSeesTheEnvironment(t *testing.T) {
	reader := git.New(isolatedGit(t, ""))

	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", credential.ConfigTokenURL)
	t.Setenv("GIT_CONFIG_VALUE_0", "https://sso.example.com/token")

	values, err := reader.Get(t.Context(), exampleHost, []string{credential.ConfigTokenURL})
	require.NoError(t, err)
	require.NotEmpty(t, values)

	values, err = reader.GetScoped(t.Context(), exampleHost, []string{credential.ConfigTokenURL})
	require.NoError(t, err)
	require.Empty(t, values)
}

// TestReaderIgnoresGitConfigVariable checks both lookups read the files that Git
// reads, and not the one named by GIT_CONFIG.
//
// Git config ignores -c for that file, so an unscoped key in it would count as
// scoped.
func TestReaderIgnoresGitConfigVariable(t *testing.T) {
	const unscoped = "[credential]\n\toauthTokenURL = https://sso.example.com/token\n"

	reader := git.New(isolatedGit(t, unscoped))

	other := filepath.Join(t.TempDir(), "other")
	err := os.WriteFile(other, []byte(unscoped+exampleConfig()), 0o600)
	require.NoError(t, err)

	t.Setenv("GIT_CONFIG", other)

	values, err := reader.Get(t.Context(), exampleHost, []string{credential.ConfigClientID})
	require.NoError(t, err)
	require.Empty(t, values)

	values, err = reader.GetScoped(t.Context(), exampleHost, []string{credential.ConfigTokenURL})
	require.NoError(t, err)
	require.Empty(t, values)
}

// TestRunnerRefusesGitConfigVariable checks Run edits nothing while GIT_CONFIG is
// set.
//
// An install script that cannot read the helper list because of the variable goes
// on to replace the list, so the edit has to fail.
func TestRunnerRefusesGitConfigVariable(t *testing.T) {
	runner := git.New(isolatedGit(t, exampleConfig()))

	tests := map[string]string{
		"set":   filepath.Join(t.TempDir(), "other"),
		"empty": "",
	}

	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GIT_CONFIG", value)

			err := runner.Run(t.Context(), "config", "--global", credential.ConfigClientSecret, "changed")
			require.ErrorIs(t, err, git.ErrConfigVariable)

			values, err := runner.Get(t.Context(), exampleHost, []string{credential.ConfigClientSecret})
			require.NoError(t, err)
			require.Empty(t, values)
		})
	}
}

func TestRunnerUnsetMissingKey(t *testing.T) {
	gitPath := isolatedGit(t, exampleConfig())
	runner := git.New(gitPath)

	err := runner.Run(
		t.Context(),
		"config",
		"--global",
		"--unset",
		"credential.https://missing.example.oauthClientId",
	)

	var gitErr *git.Error

	require.ErrorAs(t, err, &gitErr)
	require.Equal(t, git.ExitNotFound, gitErr.ExitCode)
}

func TestReaderBrokenConfig(t *testing.T) {
	gitPath := isolatedGit(t, "this is not a git config\n")
	reader := git.New(gitPath)

	values, err := reader.Get(t.Context(), exampleHost, []string{credential.ConfigClientID})
	require.Empty(t, values)
	require.Error(t, err)

	var gitErr *git.Error

	require.ErrorAs(t, err, &gitErr)
	require.NotEqual(t, git.ExitNotFound, gitErr.ExitCode)
	require.NotEqual(t, git.ExitNeverStarted, gitErr.ExitCode)
	require.NotEmpty(t, gitErr.Stderr)

	_, err = reader.GetScoped(t.Context(), exampleHost, []string{credential.ConfigClientID})
	require.ErrorAs(t, err, &gitErr)
}

func TestNeverStarted(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing-git")
	tests := []struct {
		name string
		path string
	}{
		{name: "missing binary", path: missing},
		{name: "empty path", path: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			runner := git.New(tt.path)

			var runErr error

			require.NotPanics(t, func() {
				runErr = runner.Run(t.Context(), "version")
			})
			requireNeverStarted(t, runErr)

			reader := git.New(tt.path)

			var (
				values map[string]string
				getErr error
			)

			require.NotPanics(t, func() {
				values, getErr = reader.Get(
					t.Context(),
					exampleHost,
					[]string{credential.ConfigClientID},
				)
			})
			require.Empty(t, values)
			requireNeverStarted(t, getErr)
		})
	}
}

// isolatedGit skips when git is not on PATH and points git at a temp config.
func isolatedGit(t *testing.T, body string) string {
	t.Helper()

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not on PATH")
	}

	dir := t.TempDir()
	cfg := filepath.Join(dir, "gitconfig")
	gitDir := filepath.Join(dir, "gitdir")

	err = os.Mkdir(gitDir, 0o700)
	require.NoError(t, err)

	err = os.WriteFile(cfg, []byte(body), 0o600)
	require.NoError(t, err)

	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_SYSTEM", filepath.Join(dir, "no-system-config"))
	t.Setenv("GIT_DIR", gitDir)
	t.Setenv("GIT_WORK_TREE", dir)
	t.Setenv("GIT_CONFIG_COUNT", "0")
	t.Setenv("GIT_CONFIG_PARAMETERS", "")

	return gitPath
}

func exampleConfig() string {
	return "[credential \"" + exampleHost + "\"]\n\t" +
		"oauthClientId = " + exampleID + "\n"
}

func requireNeverStarted(t *testing.T, err error) {
	t.Helper()

	var gitErr *git.Error

	require.ErrorAs(t, err, &gitErr)
	require.Equal(t, git.ExitNeverStarted, gitErr.ExitCode)
	require.Error(t, gitErr.Unwrap())
}
