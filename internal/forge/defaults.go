// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"golang.org/x/oauth2/endpoints"

	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
)

const (
	// hostGitHub is the public GitHub host.
	hostGitHub = "github.com"
	// hostGist is the public GitHub host for gists.
	hostGist = "gist." + hostGitHub
	// suffixGoogleSource ends the name of every Google Source host.
	suffixGoogleSource = ".googlesource.com"
	// hostGoogleSource is the one entry that stands for every Google Source host.
	hostGoogleSource = "*" + suffixGoogleSource

	// scopeRepo is the GitHub repository scope.
	scopeRepo = "repo"
	// scopeGist is the GitHub gist scope.
	scopeGist = "gist"
	// scopeWorkflow is the GitHub workflow scope.
	scopeWorkflow = "workflow"
	// scopeReadRepository is the GitLab read-repository scope.
	scopeReadRepository = "read_repository"
	// scopeWriteRepository is the GitLab write-repository scope.
	scopeWriteRepository = "write_repository"
	// scopeReadRepoColon is the Gitea and Forgejo read-repository scope.
	scopeReadRepoColon = "read:repository"
	// scopeWriteRepoColon is the Gitea and Forgejo write-repository scope.
	scopeWriteRepoColon = "write:repository"
	// scopeBitbucketRepo is the Bitbucket repository scope.
	scopeBitbucketRepo = "repository"
	// scopeBitbucketWrite is the Bitbucket repository-write scope.
	scopeBitbucketWrite = "repository:write"
	// scopeGerrit is the Google Source Gerrit scope.
	scopeGerrit = "https://www.googleapis.com/auth/gerritcodereview"
)

// builtinClients returns every public host, including gist.github.com.
//
// An entry records what this program knows about a host: its family, its
// endpoints, and the scopes Git needs. It carries no application of this
// project's or anyone else's. The operator registers their own on each forge
// and supplies it through credential.oauthClientId, so the consent screen names
// an application they control. The exceptions are gitea.com and codeberg.org,
// whose servers register an application for this helper themselves.
//
// GitHub, GitLab, Gitea, and Forgejo servers get the client that any other server
// of their family gets. Their entries recognize a host when Git passes no realm and
// the name has no known prefix, and save the request for published metadata. Only
// gist.github.com differs, because it signs in at github.com.
//
// Returns:
//   - []Client: built-in clients.
func builtinClients() []Client {
	servers := []Detected{
		{Host: hostGitHub, Kind: KindGitHub},
		{Host: hostGist, Kind: KindGitHub},
		{Host: "gitlab.com", Kind: KindGitLab},
		{Host: "gitlab.freedesktop.org", Kind: KindGitLab},
		{Host: "gitlab.gnome.org", Kind: KindGitLab},
		{Host: "code.videolan.org", Kind: KindGitLab},
		{Host: "salsa.debian.org", Kind: KindGitLab},
		{Host: "gitlab.haskell.org", Kind: KindGitLab},
		{Host: "gitlab.alpinelinux.org", Kind: KindGitLab},
		{Host: "codebase.helmholtz.cloud", Kind: KindGitLab},
		{Host: "invent.kde.org", Kind: KindGitLab},
		{Host: "gitea.com", Kind: KindGitea},
		{Host: "codeberg.org", Kind: KindGitea},
	}
	clients := make([]Client, 0, len(servers))

	for _, server := range servers {
		endpoint := server.Kind.profile().paths.endpointAt(httpsurl.Scheme + "://" + signInHost(server.Host))

		clients = append(clients, newClient(server.Host, server.Kind, endpoint))
	}

	return append(clients,
		newClient("bitbucket.org", KindBitbucket, endpoints.Bitbucket),
		googleClient(),
	)
}

// signInHost returns the host that signs users in and registers applications for
// a Git host.
//
// Parameters:
//   - host: Git hostname, in lowercase and without port 443.
//
// Returns:
//   - string: github.com for gist.github.com, otherwise host.
func signInHost(host string) string {
	if host == hostGist {
		return hostGitHub
	}

	return host
}

// googleClient returns the client for every Google Source host.
//
// The device endpoint is left out, because Google's device grant does not cover
// the Gerrit scope.
//
// See https://developers.google.com/identity/protocols/oauth2/limited-input-device#allowedscopes.
//
// Returns:
//   - Client: browser-flow Google Source client, awaiting operator keys.
func googleClient() Client {
	endpoint := endpoints.Google

	endpoint.DeviceAuthURL = ""

	return newClient(hostGoogleSource, KindGoogleSource, endpoint)
}
