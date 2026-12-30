// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

// Detected is the classification of one Git host.
type Detected struct {
	// Host is the Git hostname, in lowercase and without port 443.
	Host string

	// Kind is the forge family.
	Kind Kind
}

const (
	// usernameTokenAuth is the Bitbucket credential username.
	usernameTokenAuth = "x-token-auth"
	// usernameCredentialOAuth2 is the username emitted for every forge except
	// Bitbucket. It is a placeholder, not an account name.
	usernameCredentialOAuth2 = "oauth2"
	// loginParamGitHub is the GitHub authorization-URL login parameter.
	loginParamGitHub = "login"
	// loginParamGoogle is the Google authorization-URL login parameter.
	loginParamGoogle = "login_hint"

	// loopbackRedirect is the redirect URI an operator registers. It names no
	// port because the helper binds a free one for each request, and RFC 8252
	// section 7.3 has the server accept any port on a loopback address.
	loopbackRedirect = "http://127.0.0.1"

	// keyOAuthClientID is the config key suffix for the client ID.
	keyOAuthClientID = "oauthClientId"
	// keyOAuthClientSecret is the config key suffix for the client secret.
	keyOAuthClientSecret = "oauthClientSecret"
	// keyOAuthAuthURL is the config key suffix for the authorization endpoint.
	keyOAuthAuthURL = "oauthAuthURL"
	// keyOAuthTokenURL is the config key suffix for the token endpoint.
	keyOAuthTokenURL = "oauthTokenURL"

	// pathGitHubNewApplication is the GitHub application form.
	pathGitHubNewApplication = "/settings/applications/new"
	// pathGitLabApplications is the GitLab user application form.
	pathGitLabApplications = "/-/user_settings/applications"

	// registerAppSentence is the setup hint for kinds without a known form.
	registerAppSentence = "Register an OAuth application on this host with " +
		"redirect URI " + loopbackRedirect + "."
	// bitbucketSetupSentence is the setup hint for Bitbucket. The consumer form
	// sits under a workspace the operator has to pick, so it has no fixed URL.
	bitbucketSetupSentence = "Add an OAuth consumer under your Bitbucket " +
		"workspace settings with callback URL " + loopbackRedirect +
		" and repository read and write permissions."
	// googleSetupSentence is the setup hint for Google Source.
	googleSetupSentence = "Create an OAuth client ID of type Desktop app at " +
		"https://console.developers.google.com/auth/clients."
)

// RegistrationHint says where an operator registers an application.
//
// gist.github.com has no application form of its own, so every public GitHub
// host is sent to github.com.
//
// Parameters:
//   - d: detected host. Kind and Host are consulted.
//
// Returns:
//   - string: one sentence naming the form and the redirect to register.
func (d Detected) RegistrationHint() string {
	switch d.Kind.profile().setup {
	case setupGitHub:
		return gitHubSetupHint(hostGitHub)
	case setupGitHubEnterprise:
		return gitHubSetupHint(d.Host)
	case setupGitLab:
		return gitLabSetupHint(d.Host)
	case setupBitbucket:
		return bitbucketSetupSentence
	case setupGoogle:
		return googleSetupSentence
	case setupRegister:
		return registerAppSentence
	default:
		return registerAppSentence
	}
}

// SecretHint returns operator instructions when the client secret is missing.
//
// Parameters:
//   - gitURL: Git remote URL used as the credential section, such as
//     https://github.com.
//
// Returns:
//   - hint: why the secret is needed, then the key to set.
func SecretHint(gitURL string) string {
	return "Signing in with a browser needs the application's client secret on " +
		"this host. Set Git config key " +
		credentialKey(gitURL, keyOAuthClientSecret) + "."
}

// credentialKey builds a credential.<gitURL>.<name> Git config key.
//
// Parameters:
//   - gitURL: Git remote URL used as the credential section.
//   - name: config key suffix, such as oauthClientId.
//
// Returns:
//   - string: credential.<gitURL>.<name>.
func credentialKey(gitURL, name string) string {
	return "credential." + gitURL + "." + name
}

// gitHubSetupHint points operators at the GitHub application form.
//
// Parameters:
//   - host: github.com, or the GitHub Enterprise hostname.
//
// Returns:
//   - string: setup sentence with the form URL and the callback to register.
func gitHubSetupHint(host string) string {
	return "Register an OAuth application at " + schemeHTTPS + "://" + host +
		pathGitHubNewApplication + " with callback URL " + loopbackRedirect + "."
}

// gitLabSetupHint points operators at the GitLab application form.
//
// Confidential is cleared so GitLab expects no client secret, which leaves the
// operator one key to set. The two scopes are the ones Git needs to read and
// push.
//
// Parameters:
//   - host: GitLab hostname inserted into the form URL.
//
// Returns:
//   - string: setup sentence with the form URL and the values to enter.
func gitLabSetupHint(host string) string {
	return "Register an OAuth application at " + schemeHTTPS + "://" + host +
		pathGitLabApplications + " with redirect URI " + loopbackRedirect +
		", Confidential cleared, and the " + scopeReadRepository + " and " +
		scopeWriteRepository + " scopes."
}
