// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package git

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
)

// Git runs the git binary for both reading configuration and applying it.
//
// There is one type rather than a reader and a runner because both do the same
// thing: start git, capture both streams, and turn a failure into an [Error].
// Splitting them meant two constructors and two copies of the same contract
// that a caller could wire inconsistently.
//
// An empty path is not resolved here. The composition root locates the binary
// once, so a missing git is reported before any credential work starts.
type Git struct {
	// gitPath is the git binary that every method runs.
	gitPath string
}

const (
	// sectionCredential is the git config section with every key that is read.
	sectionCredential = "credential"

	// argsPerOption is the number of arguments that set one key with -c.
	argsPerOption = 2
)

// New returns a Git bound to gitPath.
//
// Parameters:
//   - gitPath: path to the git binary.
//
// Returns:
//   - *Git: git client bound to gitPath.
func New(gitPath string) *Git {
	return &Git{
		gitPath: gitPath,
	}
}

// Get returns the credential settings that apply to a URL.
//
// One git config process reads the whole credential section, so the number of
// keys does not change the cost. Any failure other than a section with no
// settings is returned. A broken git must not look like an unset key, because
// that would start a sign-in the operator did not ask for.
//
// Parameters:
//   - ctx: cancellation context for the git process.
//   - rawURL: URL used for urlmatch, such as https://example.com.
//   - keys: git config keys in the credential section, such as
//     credential.oauthClientId. A key in another section is never found.
//
// Returns:
//   - map[string]string: trimmed value of each key that has one. An empty value
//     counts as unset.
//   - error: non-nil when git failed.
func (g *Git) Get(
	ctx context.Context,
	rawURL string,
	keys []string,
) (map[string]string, error) {
	return g.credentialSection(ctx, nil, rawURL, keys)
}

// GetScoped returns the credential settings that were set for a URL.
//
// A scoped key has the form credential.<url>.<name>. Any other key applies to
// every remote, and its value is ignored.
//
// Parameters:
//   - ctx: cancellation context for the git process.
//   - rawURL: URL used for urlmatch, such as https://example.com.
//   - keys: git config keys in the credential section, such as
//     credential.oauthClientId. A key in another section is never found.
//
// Returns:
//   - map[string]string: trimmed value of each key that has a scoped one. An
//     empty value counts as unset.
//   - error: non-nil when git failed.
func (g *Git) GetScoped(
	ctx context.Context,
	rawURL string,
	keys []string,
) (map[string]string, error) {
	// -c overrides every other source, so the unscoped keys are empty here. Git
	// still prefers a scoped key over them.
	options := make([]string, 0, len(keys)*argsPerOption)
	for _, key := range keys {
		options = append(options, "-c", key+"=")
	}

	return g.credentialSection(ctx, options, rawURL, keys)
}

// Run executes git with args and discards its output.
//
// args excludes the git binary. A nil error means git exited zero. Exit code 5
// is reported as an [Error] like any other failure, and the caller decides
// whether to ignore it.
//
// Git is not started while GIT_CONFIG is set, even to an empty value. An install
// script cannot see the user's helper list then, so an edit that succeeded would
// replace it.
//
// Parameters:
//   - ctx: cancellation context for the git process.
//   - args: git arguments, excluding the binary path.
//
// Returns:
//   - error: [ErrConfigVariable] while GIT_CONFIG is set, *Error when git does not
//     start or exits non-zero, or nil.
func (g *Git) Run(ctx context.Context, args ...string) error {
	_, set := os.LookupEnv(envConfig)
	if set {
		return ErrConfigVariable
	}

	_, err := invoke(ctx, g.gitPath, args)

	return err
}

// credentialSection reads the credential section as it applies to a URL.
//
// Parameters:
//   - ctx: cancellation context for the git process.
//   - options: git options that go before the subcommand.
//   - rawURL: URL used for urlmatch.
//   - keys: git config keys to return.
//
// Returns:
//   - map[string]string: trimmed value of each key that has one.
//   - error: non-nil when git failed.
func (g *Git) credentialSection(
	ctx context.Context,
	options []string,
	rawURL string,
	keys []string,
) (map[string]string, error) {
	args := slices.Concat(
		options,
		[]string{"config", "-z", "--get-urlmatch", sectionCredential, rawURL},
	)

	stdout, err := invoke(ctx, g.gitPath, args)
	if err != nil && !absent(err, stdout) {
		return nil, err
	}

	return parseSettings(stdout, keys), nil
}

// parseSettings picks keys out of the output of git config -z.
//
// Each setting is a key, a line break and a value, and ends with a null
// character. Git leaves out the line break for a key that has no value. It
// prints the key in lowercase.
//
// See https://git-scm.com/docs/git-config#Documentation/git-config.txt--z.
//
// Parameters:
//   - stdout: captured standard output.
//   - keys: git config keys to return, in any case.
//
// Returns:
//   - map[string]string: trimmed value by key, as spelled in keys. Keys without
//     a value are left out.
func parseSettings(stdout string, keys []string) map[string]string {
	settings := make(map[string]string)

	for setting := range strings.SplitSeq(stdout, "\x00") {
		name, value, _ := strings.Cut(setting, "\n")

		settings[name] = strings.TrimSpace(value)
	}

	values := make(map[string]string, len(keys))

	for _, key := range keys {
		value := settings[strings.ToLower(key)]
		if value != "" {
			values[key] = value
		}
	}

	return values
}

// absent reports whether git config found no setting that applies.
//
// git config --get-urlmatch exits 1 with empty output then. A non-empty stderr
// or any other exit code is a broken git.
//
// Parameters:
//   - runErr: error returned by invoke.
//   - stdout: captured standard output from that invocation.
//
// Returns:
//   - bool: true when every key is unset.
func absent(runErr error, stdout string) bool {
	gitErr, matched := errors.AsType[*Error](runErr)
	if !matched {
		return false
	}

	if gitErr.ExitCode != exitKeyAbsent {
		return false
	}

	if strings.TrimSpace(stdout) != "" {
		return false
	}

	return strings.TrimSpace(gitErr.Stderr) == ""
}
