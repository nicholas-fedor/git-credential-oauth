// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package get

import "context"

// ConfigReader loads credential configuration without mutating git.
//
// A nil Deps.Config means every key is unset. A non-nil error from Get is
// returned to the caller and is never treated as an unset key.
type ConfigReader interface {
	// Get returns the git config values that apply to rawURL.
	//
	// Parameters:
	//   - ctx: cancellation and deadline.
	//   - rawURL: git URL used for urlmatch lookup.
	//   - keys: full git config keys, including the credential prefix.
	//
	// Returns:
	//   - values: trimmed value by key. An unset or empty key is left out.
	//   - err: non-nil when the lookup failed.
	Get(
		ctx context.Context,
		rawURL string,
		keys []string,
	) (values map[string]string, err error)

	// GetScoped returns the git config values that were set for a URL that
	// matches rawURL.
	//
	// A value that applies to every remote is ignored.
	//
	// Parameters:
	//   - ctx: cancellation and deadline.
	//   - rawURL: git URL used for urlmatch lookup.
	//   - keys: full git config keys, including the credential prefix.
	//
	// Returns:
	//   - values: trimmed value by key. A key with no scoped value is left out.
	//   - err: non-nil when the lookup failed.
	GetScoped(
		ctx context.Context,
		rawURL string,
		keys []string,
	) (values map[string]string, err error)
}
