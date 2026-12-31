# Security Policy

## Supported Versions

Only the latest release gets security fixes.

## Reporting a Vulnerability

Report it privately through [GitHub Security Advisories](https://github.com/nicholas-fedor/git-credential-oauth/security/advisories/new). Do not open a public issue. Please do not disclose the problem publicly until a release fixes it.

Include:

- The output of `git-credential-oauth version`
- Your operating system and the output of `git --version`
- The kind of Git host, such as GitHub or a self-hosted GitLab
- The steps that show the problem
- What an attacker could do with it

Remove every token, password and client secret from the report. The output of `git-credential-oauth get` contains a real token.

[Security](https://git-credential-oauth.nickfedor.com/latest/security/) describes what the program protects against and what you need to check yourself.
