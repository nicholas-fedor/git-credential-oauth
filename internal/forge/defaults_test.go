// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// TestBuiltinHosts pins every built-in host and its family.
//
// Several public GitLab hosts, such as salsa.debian.org, carry no gitlab.
// prefix, so the table is the only thing that classifies them. A public server
// of a self-hosted family must get the client any other server of it gets.
func TestBuiltinHosts(t *testing.T) {
	t.Parallel()

	want := map[string]Kind{
		"*.googlesource.com":       KindGoogleSource,
		"bitbucket.org":            KindBitbucket,
		"code.videolan.org":        KindGitLab,
		"codebase.helmholtz.cloud": KindGitLab,
		"codeberg.org":             KindGitea,
		"gist.github.com":          KindGitHub,
		"gitea.com":                KindGitea,
		"github.com":               KindGitHub,
		"gitlab.alpinelinux.org":   KindGitLab,
		"gitlab.com":               KindGitLab,
		"gitlab.freedesktop.org":   KindGitLab,
		"gitlab.gnome.org":         KindGitLab,
		"gitlab.haskell.org":       KindGitLab,
		"invent.kde.org":           KindGitLab,
		"salsa.debian.org":         KindGitLab,
	}

	table := New()
	require.Equal(t, slices.Sorted(maps.Keys(want)), table.Hosts(), "each host once, sorted")

	for host, kind := range want {
		client, ok := table.Lookup(host)
		require.True(t, ok, "host %q", host)
		assert.Equal(t, kind, client.Kind, "host %q", host)

		if !kind.IsSelfHosted() {
			continue
		}

		derived, err := Derive(kind, "https://"+host)
		require.NoError(t, err, "host %q", host)
		assert.Equal(t, derived, client, "host %q", host)
	}
}

// TestVendorEndpoints pins the endpoints of the hosts that nobody can deploy
// themselves.
//
// Google Source has no device URL, although the library's Google endpoint names
// one, because Google does not allow the Gerrit scope there.
func TestVendorEndpoints(t *testing.T) {
	t.Parallel()

	gitHub := oauth2.Endpoint{
		AuthURL:       "https://github.com/login/oauth/authorize",
		DeviceAuthURL: "https://github.com/login/device/code",
		TokenURL:      "https://github.com/login/oauth/access_token",
		AuthStyle:     oauth2.AuthStyleAutoDetect,
	}

	want := map[string]oauth2.Endpoint{
		"github.com":      gitHub,
		"gist.github.com": gitHub,
		"bitbucket.org": {
			AuthURL:       "https://bitbucket.org/site/oauth2/authorize",
			DeviceAuthURL: "",
			TokenURL:      "https://bitbucket.org/site/oauth2/access_token",
			AuthStyle:     oauth2.AuthStyleAutoDetect,
		},
		"chromium.googlesource.com": {
			AuthURL:       "https://accounts.google.com/o/oauth2/auth",
			DeviceAuthURL: "",
			TokenURL:      "https://oauth2.googleapis.com/token",
			AuthStyle:     oauth2.AuthStyleAutoDetect,
		},
	}

	table := New()

	for host, endpoint := range want {
		client, ok := table.Lookup(host)
		require.True(t, ok, "host %q", host)
		assert.Equal(t, endpoint, client.Endpoint, "host %q", host)
	}
}
