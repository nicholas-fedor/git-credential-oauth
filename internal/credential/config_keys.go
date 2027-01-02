// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package credential

import "strings"

// Git config keys that configure the OAuth client.
//
// Each one applies to every remote. [ScopedConfigKey] gives the form that
// applies to one remote.
const (
	// ConfigClientID is the OAuth client identifier.
	ConfigClientID = "credential.oauthClientId"

	// ConfigClientSecret is the OAuth client secret.
	ConfigClientSecret = "credential.oauthClientSecret"

	// ConfigScopes is the space-separated scope override.
	ConfigScopes = "credential.oauthScopes"

	// ConfigAuthURL is the authorization endpoint override.
	ConfigAuthURL = "credential.oauthAuthURL"

	// ConfigTokenURL is the token endpoint override.
	ConfigTokenURL = "credential.oauthTokenURL"

	// ConfigDeviceAuthURL is the device authorization endpoint override.
	ConfigDeviceAuthURL = "credential.oauthDeviceAuthURL"

	// ConfigRedirectURL is the loopback redirect URI override.
	ConfigRedirectURL = "credential.oauthRedirectURL"

	// ConfigExpiryMargin is the duration subtracted from a token expiry.
	//
	// The value is a [time.ParseDuration] string.
	ConfigExpiryMargin = "credential.oauthExpiryMargin"
)

// ScopedConfigKey returns the form of a Git config key that applies to one
// remote.
//
// Parameters:
//   - key: Git config key, such as [ConfigClientID].
//   - gitURL: URL of the remote, such as https://github.com.
//
// Returns:
//   - string: key in the form credential.<url>.<name>.
func ScopedConfigKey(key, gitURL string) string {
	section, name, _ := strings.Cut(key, ".")

	return section + "." + gitURL + "." + name
}
