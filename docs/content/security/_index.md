---
title: Security
description: What git-credential-oauth holds, what it sends where, how releases are signed, and how to report a vulnerability
weight: 8
---

## What this program holds

Nothing that outlives a request. It writes no files, keeps no cache, and runs no background process. Each `get` reads the request and the Git configuration, obtains a token, writes it to standard output for Git, and exits.

Where the token goes next is your storage helper's decision. A keyring encrypts it; `cache` keeps it in memory; `store` writes it to a plaintext file. See [Storage](/configuration/storage/).

`--verbose` diagnostics go to standard error and never include a token, refresh token, or client secret.

## Your OAuth application

This program ships no OAuth application, and no client ID or secret except for Gitea and Forgejo, whose servers register one for it. Every other forge uses an application you registered, so:

- The consent page names your application, and every grant is recorded against it.
- You can revoke every token your application has issued by revoking its authorization, or by deleting the application.
- A client secret for an application installed on people's machines cannot be kept truly secret, and OAuth treats such applications as public clients. Still keep the secret out of shared or published files. Anyone holding it can present your application's name on a consent page.

## Sign-in protections

- **PKCE.** Every browser sign-in sends an S256 code challenge, so an intercepted authorization code cannot be exchanged without the verifier this process holds.
- **State.** Every sign-in carries a random `state`. The local server refuses a request that does not carry it and keeps waiting, so a web page or an old tab cannot end the sign-in.
- **Loopback redirect.** The local server binds `127.0.0.1` only, on a port the system chooses for each sign-in, and stops when the sign-in ends. Unless you set `oauthRedirectURL`, there is no fixed port for another program to claim first.
- **HTTPS remotes only.** Git sends the credential over the connection the remote uses, so a request for a remote with any other protocol is refused.
- **Encrypted endpoints.** Every authorization, token, and device endpoint must use `https`, including one you configure. A redirect from an endpoint is followed only to an `https` address on the same host, so a redirect cannot send a code or client secret to another server.
- **Endpoint keys need a host.** An endpoint key that names a server other than the remote is used only when it is scoped to a host. Otherwise any remote could receive a token for that server.
- **Client keys need a host.** An unscoped client ID or secret is used only on a [known hostname](/forges/#how-a-host-is-classified). Any other remote could use it to receive a token from the forge that issued it.
- **Published metadata is checked.** When a self-hosted server publishes its endpoints, the document is used only if it arrived over HTTPS and its issuer and every endpoint are on the host Git asked about. A document that names an endpoint twice is rejected.
- **Issuer.** When the forge names itself in the redirect, as [RFC 9207](https://www.rfc-editor.org/rfc/rfc9207) describes, a name on a different host than the sign-in page is rejected.
- **Device sign-in page.** With `--device`, the forge's sign-in page must use `https` and be on the host that issued the code. The code may hold only letters, digits, and hyphens. Otherwise the request fails before the code is shown. Setting `oauthDeviceAuthURL` to a URL that names a server lifts the host and code limits for that server.
- **Text from a server.** Control characters in a server's error or device code are replaced before it is printed, so they cannot change what the terminal shows.
- **Bounded requests.** Each request to the forge times out after two minutes.

**Check the address of the consent page.** Every Gitea and Forgejo server knows this helper by the same client ID. A hostile server can redirect your browser to the consent page of another one, such as codeberg.org, and receive the resulting authorization code. It can do the same with any other application that has no client secret, if it knows the client ID. The issuer check stops this only when the other server names itself in the redirect.

**Check the address of the page where you enter a device code.** A hostile server can request a code from GitHub and show it to you as its own. If you approve it, that server receives a token for your GitHub account. The device sign-in page check cannot see where that page redirects your browser.

In both cases, check the page's host before you approve or enter a code. It should be the host you are cloning from or pushing to. Some forges sign you in on another host, as Google Source does on `accounts.google.com`. Continue on another host only after you confirm that it is your forge's sign-in host. Use a source you already trust, such as the forge's documentation, and not the page or the helper's message.

## Releases

Each release publishes `checksums.txt`, a Sigstore signature bundle for it made in this repository's GitHub Actions, and SBOMs. The install script always verifies the checksum, verifies the signature when `cosign` is installed, and requires the signature before installing a native package as root. [Installation](/installation/#release-verification) shows how to verify a download by hand.

## Reporting a vulnerability

Report it privately through [GitHub Security Advisories](https://github.com/nicholas-fedor/git-credential-oauth/security/advisories/new). Please do not open a public issue for a vulnerability.
