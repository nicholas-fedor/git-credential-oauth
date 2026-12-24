// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import "strings"

const (
	// prefixGitLab matches a self-hosted GitLab hostname.
	prefixGitLab = "gitlab."
	// prefixGitea matches a self-hosted Gitea hostname.
	prefixGitea = "gitea."
	// prefixForgejo matches a self-hosted Forgejo hostname.
	prefixForgejo = "forgejo."
	// prefixGitHub matches a GitHub Enterprise hostname.
	prefixGitHub = "github."
)

// Detect classifies a Git host.
//
// The registry decides first, then the realm from [ParseChallenge], then the
// hostname prefix.
//
// Parameters:
//   - reg: host registry. A nil registry is treated as a miss.
//   - host: Git hostname. Case and port 443 are ignored.
//   - wwwAuth: WWW-Authenticate header, possibly with several challenges.
//
// Returns:
//   - detected: kind and host. The host is in lowercase and without port 443.
func Detect(reg Registry, host, wwwAuth string) Detected {
	host = canonicalHost(host)

	realm, _ := ParseChallenge(wwwAuth)

	return Detected{
		Kind: detectKind(reg, host, realm),
		Host: host,
	}
}

// detectKind applies the detection order and returns the forge kind.
//
// The registry comes first because github.com and gitea.com also match the
// self-hosted github. and gitea. prefixes. A known realm wins over the prefix,
// because the server states its family and the name is only a guess.
//
// Parameters:
//   - reg: host registry. Nil is a miss.
//   - host: Git hostname, compared as given.
//   - realm: realm already parsed from the WWW-Authenticate header.
//
// Returns:
//   - Kind: detected forge family, or KindUnknown.
func detectKind(reg Registry, host, realm string) Kind {
	if kind, found := registryKind(reg, host); found {
		return kind
	}

	named, sent := prefixKind(host), realmKind(realm)

	// Forgejo sends the Gitea realm, so a forgejo. name says more than the realm.
	if sent == KindUnknown || (sent == KindGitea && named == KindForgejo) {
		return named
	}

	return sent
}

// registryKind returns the kind stored for host.
//
// Parameters:
//   - reg: host registry. Nil is a miss.
//   - host: Git hostname to look up.
//
// Returns:
//   - Kind: registry kind when found.
//   - bool: true when the host is in the registry.
func registryKind(reg Registry, host string) (Kind, bool) {
	if reg == nil {
		return KindUnknown, false
	}

	client, ok := reg.Lookup(host)
	if !ok {
		return KindUnknown, false
	}

	return client.Kind, true
}

// prefixKind maps a subdomain prefix to a kind.
//
// The github. prefix is GitHub Enterprise, not public GitHub, so callers must
// consult the registry first.
//
// Parameters:
//   - host: Git hostname, compared as given.
//
// Returns:
//   - Kind: prefix kind when one matches, or KindUnknown.
func prefixKind(host string) Kind {
	switch {
	case strings.HasPrefix(host, prefixGitLab):
		return KindGitLab
	case strings.HasPrefix(host, prefixGitea):
		return KindGitea
	case strings.HasPrefix(host, prefixForgejo):
		return KindForgejo
	case strings.HasPrefix(host, prefixGitHub):
		return KindGitHubEnterprise
	default:
		return KindUnknown
	}
}

// realmKind maps an exact realm value to a kind.
//
// realm="NotGitLab" is not GitLab. A GitHub realm on an unknown host is
// GitHub Enterprise, matching the self-hosted GitHub URL layout.
//
// Parameters:
//   - realm: realm parameter from the WWW-Authenticate header.
//
// Returns:
//   - Kind: realm kind when the value is exact, or KindUnknown.
func realmKind(realm string) Kind {
	switch realm {
	case realmGitLab:
		return KindGitLab
	case realmGitea:
		return KindGitea
	case realmForgejo:
		return KindForgejo
	case realmGitHub:
		return KindGitHubEnterprise
	default:
		return KindUnknown
	}
}
