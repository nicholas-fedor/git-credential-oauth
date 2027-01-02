// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package get

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/credential"
	"github.com/nicholas-fedor/git-credential-oauth/internal/forge"
	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
	"github.com/nicholas-fedor/git-credential-oauth/internal/oauth"
)

// fakeConfig answers git config lookups from two maps.
type fakeConfig struct {
	err      error
	scopeErr error
	values   map[string]string
	scoped   map[string]string

	// lookups and scopeLookups hold the URL of each lookup.
	lookups      []string
	scopeLookups []string
}

// Get returns the stored values and records the URL.
func (c *fakeConfig) Get(_ context.Context, rawURL string, keys []string) (map[string]string, error) {
	c.lookups = append(c.lookups, rawURL)

	if c.err != nil {
		return nil, c.err
	}

	return pick(c.values, keys), nil
}

// GetScoped returns the stored scoped values and records the URL.
func (c *fakeConfig) GetScoped(_ context.Context, rawURL string, keys []string) (map[string]string, error) {
	c.scopeLookups = append(c.scopeLookups, rawURL)

	if c.scopeErr != nil {
		return nil, c.scopeErr
	}

	return pick(c.scoped, keys), nil
}

// pick returns the values of the requested keys.
//
// A key that the service forgets to request is missing, as it is with Git.
func pick(values map[string]string, keys []string) map[string]string {
	picked := make(map[string]string)

	for _, key := range keys {
		value, found := values[key]
		if found {
			picked[key] = value
		}
	}

	return picked
}

// recordingLogger keeps every debug event and warning it receives.
type recordingLogger struct {
	debugs   []string
	warnings []string
	mu       sync.Mutex
}

func (l *recordingLogger) Info(context.Context, string, ...any)  {}
func (l *recordingLogger) Error(context.Context, string, ...any) {}

// Debug records the message and its key-value pairs.
func (l *recordingLogger) Debug(_ context.Context, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.debugs = append(l.debugs, fmt.Sprint(append([]any{msg}, args...)...))
}

// Warn records the message and its key-value pairs.
func (l *recordingLogger) Warn(_ context.Context, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.warnings = append(l.warnings, fmt.Sprint(append([]any{msg}, args...)...))
}

// failingAcquirer fails every sign-in with one error.
type failingAcquirer struct {
	err error
}

// Acquire returns the configured error.
func (a failingAcquirer) Acquire(context.Context, oauth2.Config, oauth.Input) (oauth.Token, error) {
	return oauth.Token{}, a.err
}

var (
	errLookup   = errors.New("lookup failed")
	errRejected = errors.New("client rejected")
)

// TestReadOverridesLoadsEveryKey checks each key reaches its field.
//
// A key that is read but not applied would be silently ignored, which for the
// client secret or an endpoint means a request that fails for no visible
// reason.
func TestReadOverridesLoadsEveryKey(t *testing.T) {
	t.Parallel()

	config := &fakeConfig{values: map[string]string{
		credential.ConfigClientID:      "id",
		credential.ConfigClientSecret:  "secret",
		credential.ConfigScopes:        "a b",
		credential.ConfigAuthURL:       "/authorize",
		credential.ConfigTokenURL:      "/token",
		credential.ConfigDeviceAuthURL: "/device",
		credential.ConfigRedirectURL:   "http://127.0.0.1:7171/cb",
		credential.ConfigExpiryMargin:  "5m",
	}}
	svc := Service{Deps: Deps{Config: config}}

	got, err := svc.readOverrides(t.Context(), "https://git.example.com")
	require.NoError(t, err)

	assert.Equal(t, configOverrides{
		ClientID:      "id",
		ClientSecret:  "secret",
		Scopes:        "a b",
		AuthURL:       "/authorize",
		TokenURL:      "/token",
		DeviceAuthURL: "/device",
		RedirectURL:   "http://127.0.0.1:7171/cb",
		ExpiryMargin:  "5m",
	}, got)

	assert.Equal(t, []string{"https://git.example.com"}, config.lookups, "one lookup reads every key")
}

// TestReadOverridesLeavesUnsetKeysEmpty checks a lookup that finds nothing.
func TestReadOverridesLeavesUnsetKeysEmpty(t *testing.T) {
	t.Parallel()

	svc := Service{Deps: Deps{Config: &fakeConfig{values: map[string]string{}}}}

	got, err := svc.readOverrides(t.Context(), "https://git.example.com")
	require.NoError(t, err)
	assert.Equal(t, configOverrides{}, got)
}

// TestReadOverridesStopsOnALookupFailure checks an error is not treated as unset.
//
// Reading a broken config as "nothing configured" would fall back to defaults
// the operator meant to replace.
func TestReadOverridesStopsOnALookupFailure(t *testing.T) {
	t.Parallel()

	svc := Service{Deps: Deps{Config: &fakeConfig{err: errLookup}}}

	_, err := svc.readOverrides(t.Context(), "https://git.example.com")
	require.ErrorIs(t, err, errLookup)
	assert.ErrorContains(t, err, "read git config")
}

// TestReadOverridesWithoutAConfigReader treats every key as unset.
func TestReadOverridesWithoutAConfigReader(t *testing.T) {
	t.Parallel()

	got, err := Service{}.readOverrides(t.Context(), "https://x.example")
	require.NoError(t, err)
	assert.Equal(t, configOverrides{}, got)
}

// TestGetRefusesARemoteThatIsNotHTTPS checks config is not read for a refused
// remote.
func TestGetRefusesARemoteThatIsNotHTTPS(t *testing.T) {
	t.Parallel()

	config := &fakeConfig{}
	svc := Service{Deps: Deps{Config: config}}

	_, err := svc.Get(t.Context(), credential.Request{Protocol: "http", Host: "github.com"}, Options{})
	require.ErrorIs(t, err, errInsecureRemote)
	assert.Empty(t, config.lookups)
}

// TestGetRefusesAnUnscopedEndpointKey checks which keys may send a sign-in to
// another server.
func TestGetRefusesAnUnscopedEndpointKey(t *testing.T) {
	t.Parallel()

	const (
		authorize = "https://sso.example.com/authorize"
		device    = "https://sso.example.com/device/code"
		token     = "https://sso.example.com/token"
	)

	tests := map[string]struct {
		values  map[string]string
		scoped  map[string]string
		refused string
		refresh string
		opts    Options
	}{
		"both browser endpoints": {
			values:  map[string]string{credential.ConfigAuthURL: authorize, credential.ConfigTokenURL: token},
			refused: "credential.oauthAuthURL and credential.oauthTokenURL",
		},
		"device endpoint": {
			values:  map[string]string{credential.ConfigDeviceAuthURL: device},
			refused: "credential.oauthDeviceAuthURL",
			opts:    Options{Device: true},
		},
		"authorization endpoint with a refresh token": {
			values:  map[string]string{credential.ConfigAuthURL: authorize},
			refused: "credential.oauthAuthURL",
			refresh: "refresh-token",
		},
		"only one key scoped": {
			values:  map[string]string{credential.ConfigAuthURL: authorize, credential.ConfigTokenURL: token},
			scoped:  map[string]string{credential.ConfigAuthURL: authorize},
			refused: "credential.oauthTokenURL",
		},
		"scoped key with another value": {
			values:  map[string]string{credential.ConfigTokenURL: token},
			scoped:  map[string]string{credential.ConfigTokenURL: "https://new.example.com/token"},
			refused: "credential.oauthTokenURL",
		},
		"URL without a scheme": {
			values:  map[string]string{credential.ConfigTokenURL: "//sso.example.com/token"},
			refused: "credential.oauthTokenURL",
		},
		"scoped keys": {
			values: map[string]string{credential.ConfigAuthURL: authorize, credential.ConfigTokenURL: token},
			scoped: map[string]string{credential.ConfigAuthURL: authorize, credential.ConfigTokenURL: token},
		},
		"server is the remote": {
			values: map[string]string{credential.ConfigTokenURL: "https://GIT.example.com:443/token"},
		},
		"path": {
			values: map[string]string{credential.ConfigTokenURL: "/token"},
		},
		"device endpoint in a browser sign-in": {
			values: map[string]string{credential.ConfigDeviceAuthURL: device},
		},
		"authorization endpoint in a device sign-in": {
			values: map[string]string{credential.ConfigAuthURL: authorize},
			opts:   Options{Device: true},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// With no registry, a request that passes the check stops before it
			// contacts a server.
			svc := Service{Deps: Deps{Config: &fakeConfig{values: tt.values, scoped: tt.scoped}}}

			req := credential.Request{Host: "git.example.com", OAuthRefreshToken: tt.refresh}

			_, err := svc.Get(t.Context(), req, tt.opts)
			if tt.refused == "" {
				require.ErrorIs(t, err, errNilRegistry)

				return
			}

			require.ErrorIs(t, err, errUnscopedEndpoint)
			assert.ErrorContains(t, err, `"git.example.com" cannot use the server it names: `+tt.refused+". ")
		})
	}
}

// TestGetStopsWhenTheScopeIsUnknown checks a failed lookup is not treated as a
// scoped key.
func TestGetStopsWhenTheScopeIsUnknown(t *testing.T) {
	t.Parallel()

	for key, value := range map[string]string{
		credential.ConfigTokenURL: "https://sso.example.com/token",
		credential.ConfigClientID: "id",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			svc := Service{Deps: Deps{
				Config: &fakeConfig{values: map[string]string{key: value}, scopeErr: errLookup},
				Forges: forge.New(),
			}}

			_, err := svc.Get(canceledContext(t), credential.Request{Host: "git.example.invalid"}, Options{})
			require.ErrorIs(t, err, errLookup)
			assert.ErrorContains(t, err, key)
		})
	}
}

// TestEnforceScopeOnAClient checks which client IDs and secrets a remote may
// receive.
func TestEnforceScopeOnAClient(t *testing.T) {
	t.Parallel()

	const (
		builtIn = "gitlab.com"
		other   = "gitlab.example.com"
	)

	both := configOverrides{ClientID: "id", ClientSecret: "secret"}

	tests := map[string]struct {
		scoped map[string]string
		host   string
		want   configOverrides
	}{
		"built-in host": {
			host: builtIn,
			want: both,
		},
		"built-in host on the default port": {
			host: builtIn + ":443",
			want: both,
		},
		"built-in host in mixed case": {
			host: "GitLab.com",
			want: both,
		},
		"built-in Google Source host": {
			host: "chromium.googlesource.com",
			want: both,
		},
		"built-in name on another port": {
			host: builtIn + ":8443",
			want: configOverrides{Ignored: []string{credential.ConfigClientID, credential.ConfigClientSecret}},
		},
		"neither key scoped": {
			host: other,
			want: configOverrides{Ignored: []string{credential.ConfigClientID, credential.ConfigClientSecret}},
		},
		"only the client ID scoped": {
			host:   other,
			scoped: map[string]string{credential.ConfigClientID: "id"},
			want: configOverrides{
				ClientID: "id",
				Ignored:  []string{credential.ConfigClientSecret},
			},
		},
		"both keys scoped, with new values": {
			host:   other,
			scoped: map[string]string{credential.ConfigClientID: "new-id", credential.ConfigClientSecret: "new-secret"},
			want: configOverrides{
				ClientID:     "new-id",
				ClientSecret: "new-secret",
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc := Service{Deps: Deps{Config: &fakeConfig{scoped: tt.scoped}, Forges: forge.New()}}

			got, err := svc.enforceScope(t.Context(), "https://"+tt.host, both, Options{})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestEnforceScopeLooksUpTheScopeOnce checks the second lookup is made only when
// a key needs a host scope, and covers every such key at once.
func TestEnforceScopeLooksUpTheScopeOnce(t *testing.T) {
	t.Parallel()

	const (
		builtIn = "https://github.com"
		other   = "https://gitlab.example.com"
	)

	client := configOverrides{ClientID: "id", ClientSecret: "secret"}
	everything := configOverrides{
		ClientID:     "id",
		ClientSecret: "secret",
		AuthURL:      "https://sso.example.com/authorize",
		TokenURL:     "https://sso.example.com/token",
	}

	tests := map[string]struct {
		gitURL    string
		overrides configOverrides
		want      []string
	}{
		"nothing is set":            {gitURL: other},
		"client on a built-in host": {gitURL: builtIn, overrides: client},
		"scopes and a path":         {gitURL: other, overrides: configOverrides{Scopes: "a", TokenURL: "/token"}},
		"client on another host":    {gitURL: other, overrides: client, want: []string{other}},
		"client and both endpoints": {gitURL: other, overrides: everything, want: []string{other}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := &fakeConfig{scoped: map[string]string{
				credential.ConfigClientID:     tt.overrides.ClientID,
				credential.ConfigClientSecret: tt.overrides.ClientSecret,
				credential.ConfigAuthURL:      tt.overrides.AuthURL,
				credential.ConfigTokenURL:     tt.overrides.TokenURL,
			}}
			svc := Service{Deps: Deps{Config: config, Forges: forge.New()}}

			got, err := svc.enforceScope(t.Context(), tt.gitURL, tt.overrides, Options{})
			require.NoError(t, err)
			assert.Equal(t, tt.overrides, got)
			assert.Equal(t, tt.want, config.scopeLookups)
		})
	}
}

// TestGetDoesNotUseAnUnscopedClient checks the request stops and says why the
// keys were not enough.
func TestGetDoesNotUseAnUnscopedClient(t *testing.T) {
	t.Parallel()

	log := &recordingLogger{}
	svc := Service{Deps: Deps{
		Config: &fakeConfig{values: map[string]string{credential.ConfigClientID: "id", credential.ConfigClientSecret: "secret"}},
		Forges: forge.New(),
		Log:    log,
	}}

	_, err := svc.Get(canceledContext(t), credential.Request{Host: "gitlab.example.invalid"}, Options{})
	require.ErrorIs(t, err, ErrMissingConfig)
	require.ErrorContains(t, err, "credential.https://gitlab.example.invalid.oauthClientId")
	require.ErrorContains(t, err, "applies to every remote: credential.oauthClientId and credential.oauthClientSecret.")
	require.Len(t, log.warnings, 1)
	assert.Contains(t, log.warnings[0], credential.ConfigClientID)
}

// TestGetNamesAnIgnoredSecretWhenTheSignInFails checks a rejected client is
// explained by the secret that was left out.
func TestGetNamesAnIgnoredSecretWhenTheSignInFails(t *testing.T) {
	t.Parallel()

	svc := Service{Deps: Deps{
		Config: &fakeConfig{
			values: map[string]string{credential.ConfigClientID: "id", credential.ConfigClientSecret: "secret"},
			scoped: map[string]string{credential.ConfigClientID: "id"},
		},
		Auth:   failingAcquirer{err: errRejected},
		Forges: forge.New(),
	}}

	_, err := svc.Get(canceledContext(t), credential.Request{Host: "github.example.invalid"}, Options{})
	require.ErrorIs(t, err, errRejected)
	assert.EqualError(t, err, "acquire oauth token: client rejected."+ignoredHint([]string{credential.ConfigClientSecret}))
}

// TestGetSaysHowToFixARefusedSignIn checks the message for a refusal ends with
// what the user can do about it.
//
// The host is a Forgejo server, which sends the Gitea realm.
func TestGetSaysHowToFixARefusedSignIn(t *testing.T) {
	t.Parallel()

	const revoke = " Revoke the earlier approval at " +
		"https://forgejo.example.invalid/user/settings/applications, then run the command again."

	tests := map[string]struct {
		values map[string]string
		reason string
		want   string
	}{
		"changed scopes": {
			reason: "a grant exists with different scope",
			want: `authorization error: "server_error": "a grant exists with different scope".` +
				revoke,
		},
		"changed scopes and an ignored key": {
			values: map[string]string{credential.ConfigClientID: "id"},
			reason: "a grant exists with different scope",
			want: `authorization error: "server_error": "a grant exists with different scope".` +
				revoke + ignoredHint([]string{credential.ConfigClientID}),
		},
		"another reason": {
			reason: "cannot create a grant",
			want:   `authorization error: "server_error": "cannot create a grant"`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc := Service{Deps: Deps{
				Config: &fakeConfig{values: tt.values},
				Auth: failingAcquirer{
					err: &oauth.AuthorizationError{Code: "server_error", Reason: tt.reason},
				},
				Forges: forge.New(),
			}}

			_, err := svc.Get(canceledContext(t), credential.Request{
				Host:    "forgejo.example.invalid",
				WWWAuth: []string{`Basic realm="Gitea"`},
			}, Options{})
			require.EqualError(t, err, "acquire oauth token: "+tt.want)
		})
	}
}

// TestGetNamesAMissingSecret checks the request stops before the browser and says
// which key to set.
//
// The acquirer has no browser, so a sign-in that got that far would fail with
// another error.
func TestGetNamesAMissingSecret(t *testing.T) {
	t.Parallel()

	const host = "github.example.invalid"

	tests := map[string]struct {
		values  map[string]string
		ignored []string
	}{
		"no secret": {
			values: map[string]string{credential.ConfigClientID: "id"},
		},
		"secret without a host": {
			values:  map[string]string{credential.ConfigClientID: "id", credential.ConfigClientSecret: "secret"},
			ignored: []string{credential.ConfigClientSecret},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc := Service{Deps: Deps{
				Config: &fakeConfig{values: tt.values, scoped: map[string]string{credential.ConfigClientID: "id"}},
				Auth:   &oauth.ConfigAcquirer{},
				Forges: forge.New(),
			}}

			_, err := svc.Get(canceledContext(t), credential.Request{Host: host}, Options{})
			require.ErrorIs(t, err, ErrMissingConfig)
			assert.EqualError(t, err, forge.SecretHint("https://"+host)+ignoredHint(tt.ignored))
		})
	}
}

// TestAcquireWithoutAnAcquirer fails rather than panics.
func TestAcquireWithoutAnAcquirer(t *testing.T) {
	t.Parallel()

	_, err := Service{}.acquire(t.Context(), &resolution{})
	require.ErrorIs(t, err, errNilAcquirer)
}

// TestWrapAcquireKeepsTheDeviceSentinel covers both wrapping paths.
func TestWrapAcquireKeepsTheDeviceSentinel(t *testing.T) {
	t.Parallel()

	device := wrapAcquire(fmt.Errorf("inner: %w", oauth.ErrDeviceUnsupported), &resolution{})
	require.ErrorIs(t, device, oauth.ErrDeviceUnsupported)
	assert.Contains(t, device.Error(), "device flow unsupported")

	other := wrapAcquire(errLookup, &resolution{})
	require.ErrorIs(t, other, errLookup)
	assert.Contains(t, other.Error(), "acquire oauth token")
}

// TestNoteWarningsReportsBothFindings covers the two non-fatal warnings.
func TestNoteWarningsReportsBothFindings(t *testing.T) {
	t.Parallel()

	log := &recordingLogger{}
	svc := Service{Deps: Deps{Log: log}}

	svc.noteWarnings(t.Context(), &resolution{
		Detected:      forge.Detected{Kind: forge.KindGitea},
		Scopes:        []string{"read_repository", "read:repository"},
		MarginRaw:     "soon",
		MarginInvalid: true,
	})

	require.Len(t, log.warnings, 2)
	assert.Contains(t, log.warnings[0], "invalid oauth expiry margin")
	assert.Contains(t, log.warnings[0], "soon")
	assert.Contains(t, log.warnings[1], "read_repository")
	assert.NotContains(t, log.warnings[1], "read:repository")
}

// TestNoteWarningsIsQuietWhenNothingIsWrong checks no false alarms.
func TestNoteWarningsIsQuietWhenNothingIsWrong(t *testing.T) {
	t.Parallel()

	log := &recordingLogger{}
	svc := Service{Deps: Deps{Log: log}}

	svc.noteWarnings(t.Context(), &resolution{
		Detected: forge.Detected{Kind: forge.KindGitLab},
		Scopes:   []string{"read_repository"},
	})

	assert.Empty(t, log.warnings, "GitLab scopes are right for GitLab")
	assert.Empty(t, log.debugs)
}

// TestWarningsTolerateANilLogger checks a missing logger is not a crash.
func TestWarningsTolerateANilLogger(t *testing.T) {
	t.Parallel()

	assert.NotPanics(t, func() {
		warnInvalidMargin(t.Context(), nil, "x")
		noteScopeShape(t.Context(), nil, forge.KindGitea, []string{"read_repository"})
		noteIgnoredMetadata(t.Context(), nil, "git.example.com", errLookup)
	})
}

// TestGetLogsWhyMetadataWasIgnored checks the reason is logged although the
// request stops for another cause. It is a debug event, not a warning.
func TestGetLogsWhyMetadataWasIgnored(t *testing.T) {
	t.Parallel()

	log := &recordingLogger{}
	svc := Service{Deps: Deps{Forges: forge.New(), Log: log}}

	_, err := svc.Get(canceledContext(t), credential.Request{Host: "gitlab.example.invalid"}, Options{})
	require.ErrorIs(t, err, ErrMissingConfig)

	assert.Empty(t, log.warnings)
	require.Len(t, log.debugs, 1)
	assert.Contains(t, log.debugs[0], "gitlab.example.invalid")
	assert.Contains(t, log.debugs[0], context.Canceled.Error())
}

// TestGetLogsFindingsWhenAnEndpointIsBad checks a rejected endpoint does not
// hide what else was learned about the request.
func TestGetLogsFindingsWhenAnEndpointIsBad(t *testing.T) {
	t.Parallel()

	const (
		host     = "gitea.example.invalid"
		tokenURL = "http://" + host + "/oauth/token"
	)

	log := &recordingLogger{}
	svc := Service{Deps: Deps{
		Config: &fakeConfig{
			values: map[string]string{
				credential.ConfigTokenURL:     tokenURL,
				credential.ConfigExpiryMargin: "soon",
				credential.ConfigScopes:       "read_repository",
			},
			scoped: map[string]string{credential.ConfigTokenURL: tokenURL},
		},
		Forges: forge.New(),
		Log:    log,
	}}

	_, err := svc.Get(canceledContext(t), credential.Request{Host: host}, Options{})
	require.ErrorIs(t, err, httpsurl.ErrInsecure)

	require.Len(t, log.warnings, 2)
	assert.Contains(t, log.warnings[0], "soon")
	assert.Contains(t, log.warnings[1], "read_repository")
	require.Len(t, log.debugs, 1)
	assert.Contains(t, log.debugs[0], host)
	assert.Contains(t, log.debugs[0], context.Canceled.Error())
}

// TestNowUsesTheInjectedClock covers both clock sources.
func TestNowUsesTheInjectedClock(t *testing.T) {
	t.Parallel()

	fixed := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	assert.Equal(t, fixed, Service{Deps: Deps{Now: func() time.Time { return fixed }}}.now())

	before := time.Now()
	assert.False(t, Service{}.now().Before(before), "the default clock is the wall clock")
}
