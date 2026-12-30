// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"time"

	json "encoding/json/v2"

	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
)

// Metadata is the subset of RFC 8414 this client uses.
//
// The JSON names are the wire names RFC 8414 defines, so they do not follow Go
// naming.
//
//nolint:tagliatelle // RFC 8414 fixes these names on the wire.
type Metadata struct {
	// Issuer is the identifier of this authorization server.
	Issuer string `json:"issuer"`

	// AuthorizationEndpoint is where the user authorizes.
	AuthorizationEndpoint string `json:"authorization_endpoint"`

	// TokenEndpoint is where a code or refresh token is exchanged.
	TokenEndpoint string `json:"token_endpoint"`

	// DeviceAuthorizationEndpoint is where a device grant starts, when offered.
	DeviceAuthorizationEndpoint string `json:"device_authorization_endpoint"`

	// GrantTypesSupported lists the grants this server offers.
	GrantTypesSupported []string `json:"grant_types_supported"`

	// CodeChallengeMethodsSupported lists the PKCE methods this server accepts.
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
}

const (
	// metadataPath is the well-known location of authorization server metadata.
	//
	// RFC 8414 section 3 appends this path to the issuer URL.
	metadataPath = "/.well-known/oauth-authorization-server"

	// metadataLimit bounds a metadata document.
	//
	// A host that answers with an unbounded body must not be able to exhaust the
	// helper's memory during a credential request.
	metadataLimit = 1 << 20

	// metadataTimeout bounds one metadata fetch.
	//
	// Without it a host that accepts a connection and never answers would hang a
	// credential request.
	metadataTimeout = 10 * time.Second

	// maxRedirects is the most redirects one request follows.
	maxRedirects = 10

	// grantDevice is the name RFC 8628 section 4 gives the device grant.
	grantDevice = "urn:ietf:params:oauth:grant-type:device_code"

	// grantDeviceGitLab is the name GitLab lists for the device grant.
	grantDeviceGitLab = "device_code"
)

var (
	// errMetadataStatus means the metadata endpoint answered unexpectedly.
	errMetadataStatus = errors.New("authorization server metadata status")

	// errMetadataBody means the metadata document could not be decoded.
	errMetadataBody = errors.New("authorization server metadata body")

	// errMetadataIssuer means the document named a different host.
	errMetadataIssuer = errors.New("authorization server metadata issuer")

	// errMetadataEndpoints means the document left out an endpoint that every
	// sign-in needs.
	errMetadataEndpoints = errors.New(
		"authorization server metadata has no authorization or token endpoint",
	)

	// errRedirect means a request was redirected to a URL that is not https or
	// is on another host, or was redirected too many times.
	errRedirect = errors.New("redirect refused")
)

// Discover reads authorization server metadata for host.
//
// RFC 9700 section 2.6 recommends that a client use RFC 8414 metadata when it
// is available, and names misconfigured endpoint URLs as the reason: an
// endpoint copied into a wrong host belongs to somebody else. A provider that
// publishes metadata therefore gets its endpoints from the provider rather than
// from this table.
//
// A missing document is not a failure. Most forges do not publish one, so the
// caller falls back to the built-in or derived client.
//
// The document is only ever read over https and from host. It decides where the
// user signs in, so a redirect to a cleartext URL or another host is an error.
//
// Parameters:
//   - ctx: cancellation and deadline for the fetch.
//   - host: Git hostname, including a port when present.
//   - client: HTTP client. Nil uses a client with a 10-second timeout. Its
//     redirect policy is not used.
//
// Returns:
//   - metadata: published endpoints and capabilities.
//   - found: false when the host publishes no document.
//   - error: the fetch failed for a reason other than the document being
//     absent.
func Discover(
	ctx context.Context,
	host string,
	client *http.Client,
) (Metadata, bool, error) {
	if client == nil {
		client = &http.Client{Timeout: metadataTimeout}
	}

	// The copy keeps the redirect policy off a client the caller may share.
	fetcher := *client

	fetcher.CheckRedirect = CheckRedirect

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		issuerHostPath(host),
		http.NoBody,
	)
	if err != nil {
		return Metadata{}, false, fmt.Errorf("build metadata request: %w", err)
	}

	resp, err := fetcher.Do(req)
	if err != nil {
		return Metadata{}, false, fmt.Errorf("fetch metadata: %w", err)
	}

	defer func() {
		_ = resp.Body.Close()
	}()

	published, err := metadataPublished(resp)
	if err != nil || !published {
		return Metadata{}, false, err
	}

	meta, err := parseMetadata(resp.Body, host)
	if err != nil {
		return Metadata{}, false, err
	}

	return meta, true, nil
}

// SupportsPKCES256 reports whether the provider accepts an S256 challenge.
//
// RFC 7636 section 4.4 has the client verify this. A provider that lists only
// plain would reject the S256 challenge this client always sends.
//
// Returns:
//   - bool: true when S256 is listed. A document that lists nothing is assumed
//     to accept it, because RFC 6749 does not make the list mandatory.
func (m Metadata) SupportsPKCES256() bool {
	if len(m.CodeChallengeMethodsSupported) == 0 {
		return true
	}

	return slices.Contains(m.CodeChallengeMethodsSupported, "S256")
}

// supportsDeviceGrant reports whether the document lists the device grant.
//
// Returns:
//   - bool: false for a document that lists no grants, because the default in
//     RFC 8414 section 2 leaves the device grant out.
func (m Metadata) supportsDeviceGrant() bool {
	return slices.Contains(m.GrantTypesSupported, grantDevice) ||
		slices.Contains(m.GrantTypesSupported, grantDeviceGitLab)
}

// issuerHostPath returns the metadata URL for a host.
//
// RFC 8414 section 3 places metadata under the issuer, and for a host that is
// itself the issuer the well-known path sits at the root.
//
// Parameters:
//   - host: Git hostname, including a port when present.
//
// Returns:
//   - string: absolute metadata URL.
func issuerHostPath(host string) string {
	return httpsurl.Scheme + "://" + host + metadataPath
}

// CheckRedirect allows up to 10 redirects, each to an https URL on the host
// that was first asked.
//
// It is the redirect policy for every request to a forge. Assign it to
// [http.Client.CheckRedirect]. Another host could otherwise receive a code or
// client secret, or answer for a server the user trusts.
//
// Parameters:
//   - req: request the redirect would send.
//   - via: requests already sent, oldest first.
//
// Returns:
//   - error: non-nil when the redirect must not be followed.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != httpsurl.Scheme {
		return fmt.Errorf("%w: %q is not https", errRedirect, req.URL)
	}

	if !httpsurl.SameHost(req.URL.Host, via[0].URL.Host) {
		return fmt.Errorf("%w: %q is not %q", errRedirect, req.URL.Host, via[0].URL.Host)
	}

	if len(via) >= maxRedirects {
		return fmt.Errorf("%w: stopped after %d", errRedirect, len(via))
	}

	return nil
}

// metadataPublished reports whether a response holds a metadata document.
//
// A host with no metadata answers 404. A host that will not answer at all
// answers 405, which some servers send for an unknown well-known path.
//
// Parameters:
//   - resp: metadata response.
//
// Returns:
//   - bool: false when the host publishes no document.
//   - error: any other status.
func metadataPublished(resp *http.Response) (bool, error) {
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return false, nil
	default:
		return false, fmt.Errorf("%w: %s", errMetadataStatus, resp.Status)
	}
}

// parseMetadata decodes and validates a metadata document.
//
// The issuer has to match the host that was asked. A document naming a
// different issuer is the redirect this feature exists to prevent.
//
// encoding/json/v2 is used rather than the v1 package for two reasons. It
// rejects a document that names the same field twice, and a second
// token_endpoint would make the first one a decoy. It also rejects invalid
// UTF-8 rather than replacing it with U+FFFD, so a mangled issuer cannot be
// silently repaired into a different hostname.
//
// The import is aliased to json because that is the package clause, while the
// path ends in v2.
//
// Parameters:
//   - body: metadata document.
//   - host: Git hostname the document was fetched from.
//
// Returns:
//   - Metadata: published endpoints and capabilities.
//   - error: the body was unreadable, not JSON, or named another issuer.
func parseMetadata(body io.Reader, host string) (Metadata, error) {
	var meta Metadata

	// The reader is bounded so a host cannot answer with an unbounded body and
	// exhaust this process during a credential request.
	readErr := json.UnmarshalRead(io.LimitReader(body, metadataLimit), &meta)
	if readErr != nil {
		return Metadata{}, fmt.Errorf("%w: %w", errMetadataBody, readErr)
	}

	issuerErr := validateIssuer(meta.Issuer, host)
	if issuerErr != nil {
		return Metadata{}, issuerErr
	}

	return meta, nil
}

// validateIssuer checks the document belongs to the host that served it.
//
// RFC 8414 section 3.3 requires the issuer to match the URL the metadata was
// fetched from. A mismatch means the host served someone else's document, which
// is the exact misconfiguration this feature is meant to catch rather than
// follow.
//
// Parameters:
//   - issuer: issuer field from the document.
//   - host: Git hostname the document was fetched from.
//
// Returns:
//   - error: errMetadataIssuer when the issuer names another host.
func validateIssuer(issuer, host string) error {
	if issuer == "" {
		return fmt.Errorf("%w: document names no issuer", errMetadataIssuer)
	}

	parsed, err := url.Parse(issuer)
	if err != nil {
		return fmt.Errorf("%w: %w", errMetadataIssuer, err)
	}

	if !httpsurl.SameHost(parsed.Host, host) {
		return fmt.Errorf(
			"%w: %q does not match host %q",
			errMetadataIssuer, issuer, host,
		)
	}

	return nil
}
