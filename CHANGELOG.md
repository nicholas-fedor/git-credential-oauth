<!-- markdownlint-disable MD024 -->
# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Switch to install-cosign-action by @nicholas-fedor in [#196](https://github.com/nicholas-fedor/git-credential-oauth/pull/196)

### Chores

- Update peter-evans/create-pull-request action to v8.1.7 by @renovate[bot] in [#198](https://github.com/nicholas-fedor/git-credential-oauth/pull/198)
- Bump copyright year to 2027 by @nicholas-fedor in [#194](https://github.com/nicholas-fedor/git-credential-oauth/pull/194)
- Update peter-evans/create-pull-request action to v8.1.6 by @renovate[bot] in [#192](https://github.com/nicholas-fedor/git-credential-oauth/pull/192)
- Update dependency hugo to v0.174.0 by @renovate[bot] in [#190](https://github.com/nicholas-fedor/git-credential-oauth/pull/190)

## [0.2.1] - 2026-12-31

### Added

- Add a security policy by @nicholas-fedor in [#188](https://github.com/nicholas-fedor/git-credential-oauth/pull/188)

### Changed

- Leave generated mocks out of coverage by @nicholas-fedor in [#180](https://github.com/nicholas-fedor/git-credential-oauth/pull/180)
- Run golangci-lint for changes to tools by @nicholas-fedor in [#178](https://github.com/nicholas-fedor/git-credential-oauth/pull/178)
- Correct code comments and the unconfigure description by @nicholas-fedor in [#176](https://github.com/nicholas-fedor/git-credential-oauth/pull/176)
- Merge the two GitHub kinds by @nicholas-fedor in [#172](https://github.com/nicholas-fedor/git-credential-oauth/pull/172)
- Move the scope checks into the forge package by @nicholas-fedor in [#168](https://github.com/nicholas-fedor/git-credential-oauth/pull/168)
- Check https addresses in one place by @nicholas-fedor in [#166](https://github.com/nicholas-fedor/git-credential-oauth/pull/166)
- Read the git config in one lookup by @nicholas-fedor in [#164](https://github.com/nicholas-fedor/git-credential-oauth/pull/164)
- Publish versioned docs and add a logo by @nicholas-fedor in [#145](https://github.com/nicholas-fedor/git-credential-oauth/pull/145)

### Chores

- Update module github.com/imfing/hextra to v0.13.1 in the docs site by @renovate[bot] in [#153](https://github.com/nicholas-fedor/git-credential-oauth/pull/153)
- Update peter-evans/create-pull-request action to v8.1.5 by @renovate[bot] in [#154](https://github.com/nicholas-fedor/git-credential-oauth/pull/154)
- Update nicholas-fedor/actionlint-action action to v1.0.21 by @renovate[bot] in [#151](https://github.com/nicholas-fedor/git-credential-oauth/pull/151)
- Update dependency hugo to v0.173.2 by @renovate[bot] in [#149](https://github.com/nicholas-fedor/git-credential-oauth/pull/149)
- Update nicholas-fedor/govulncheck-action action to v1.1.4 by @renovate[bot] in [#147](https://github.com/nicholas-fedor/git-credential-oauth/pull/147)

### Fixed

- Require the release signature by @nicholas-fedor in [#186](https://github.com/nicholas-fedor/git-credential-oauth/pull/186)
- Stop the script when it is interrupted by @nicholas-fedor in [#184](https://github.com/nicholas-fedor/git-credential-oauth/pull/184)
- Report failed steps and clean up under zsh by @nicholas-fedor in [#182](https://github.com/nicholas-fedor/git-credential-oauth/pull/182)
- Ignore credential operations the helper does not know by @nicholas-fedor in [#174](https://github.com/nicholas-fedor/git-credential-oauth/pull/174)
- Log why published metadata was ignored by @nicholas-fedor in [#162](https://github.com/nicholas-fedor/git-credential-oauth/pull/162)
- Name only the missing keys in the setup message by @nicholas-fedor in [#160](https://github.com/nicholas-fedor/git-credential-oauth/pull/160)
- Take the redirect while the browser command still runs by @nicholas-fedor in [#158](https://github.com/nicholas-fedor/git-credential-oauth/pull/158)
- Keep the device sign-in alive when a connection is lost by @nicholas-fedor in [#156](https://github.com/nicholas-fedor/git-credential-oauth/pull/156)

### Removed

- Remove the unused PKCE flag by @nicholas-fedor in [#170](https://github.com/nicholas-fedor/git-credential-oauth/pull/170)

## [0.2.0] - 2026-12-25

### Changed

- Build every self-hosted client from its profile by @nicholas-fedor in [#131](https://github.com/nicholas-fedor/git-credential-oauth/pull/131)

### Chores

- Update codecov/codecov-action action to v7.2.0 by @renovate[bot] in [#119](https://github.com/nicholas-fedor/git-credential-oauth/pull/119)
- Update golangci/golangci-lint-action action to v10 by @renovate[bot] in [#99](https://github.com/nicholas-fedor/git-credential-oauth/pull/99)
- Update nicholas-fedor/actionlint-action action to v1.0.20 by @renovate[bot] in [#104](https://github.com/nicholas-fedor/git-credential-oauth/pull/104)

### Fixed

- Ignore requests that are not the redirect by @nicholas-fedor in [#143](https://github.com/nicholas-fedor/git-credential-oauth/pull/143)
- Repeat a token request only when the client is refused by @nicholas-fedor in [#141](https://github.com/nicholas-fedor/git-credential-oauth/pull/141)
- Poll once per interval in the device grant by @nicholas-fedor in [#139](https://github.com/nicholas-fedor/git-credential-oauth/pull/139)
- Make the device grant work on self-hosted GitLab by @nicholas-fedor in [#137](https://github.com/nicholas-fedor/git-credential-oauth/pull/137)
- Protect the helper list when GIT_CONFIG is set by @nicholas-fedor in [#133](https://github.com/nicholas-fedor/git-credential-oauth/pull/133)
- Ask Gitea for repository access only by @nicholas-fedor in [#129](https://github.com/nicholas-fedor/git-credential-oauth/pull/129)
- Trust the realm a server sends over its hostname prefix by @nicholas-fedor in [#127](https://github.com/nicholas-fedor/git-credential-oauth/pull/127)
- Stop before the browser opens when a required client secret is missing by @nicholas-fedor in [#125](https://github.com/nicholas-fedor/git-credential-oauth/pull/125)
- Support every Google Source host by @nicholas-fedor in [#123](https://github.com/nicholas-fedor/git-credential-oauth/pull/123)
- Ignore an unscoped client ID and secret on other hosts by @nicholas-fedor in [#121](https://github.com/nicholas-fedor/git-credential-oauth/pull/121)
- Refuse an unscoped endpoint key that names another server by @nicholas-fedor in [#117](https://github.com/nicholas-fedor/git-credential-oauth/pull/117)
- Refuse a device sign-in that points to another server by @nicholas-fedor in [#115](https://github.com/nicholas-fedor/git-credential-oauth/pull/115)
- Stop untrusted input from changing sign-ins and terminal output by @nicholas-fedor in [#113](https://github.com/nicholas-fedor/git-credential-oauth/pull/113)
- Open the sign-in page without cmd on Windows by @nicholas-fedor in [#111](https://github.com/nicholas-fedor/git-credential-oauth/pull/111)
- Keep sign-ins on the requested host and https by @nicholas-fedor in [#106](https://github.com/nicholas-fedor/git-credential-oauth/pull/106)
- Fix golangci-lint configuration check by @nicholas-fedor in [#108](https://github.com/nicholas-fedor/git-credential-oauth/pull/108)

### Tests

- Check that Windows passes the whole sign-in URL by @nicholas-fedor in [#135](https://github.com/nicholas-fedor/git-credential-oauth/pull/135)

## [0.1.3] - 2026-12-22

### Chores

- Update nicholas-fedor/go-proxy-pull-action action to v1.1.53 by @renovate[bot] in [#102](https://github.com/nicholas-fedor/git-credential-oauth/pull/102)
- Update securego/gosec action to v2.31.0 by @renovate[bot] in [#100](https://github.com/nicholas-fedor/git-credential-oauth/pull/100)
- Update step-security/harden-runner action to v2.24.1 by @renovate[bot] in [#97](https://github.com/nicholas-fedor/git-credential-oauth/pull/97)
- Update module github.com/stretchr/objx to v0.9.0 by @renovate[bot] in [#95](https://github.com/nicholas-fedor/git-credential-oauth/pull/95)
- Update nicholas-fedor/govulncheck-action action to v1.1.3 by @renovate[bot] in [#93](https://github.com/nicholas-fedor/git-credential-oauth/pull/93)
- Update peter-evans/create-pull-request action to v8.1.4 by @renovate[bot] in [#92](https://github.com/nicholas-fedor/git-credential-oauth/pull/92)
- Update github/codeql-action action to v4.39.7 by @renovate[bot] in [#91](https://github.com/nicholas-fedor/git-credential-oauth/pull/91)
- Update module golang.org/x/text to v0.45.0 by @renovate[bot] in [#88](https://github.com/nicholas-fedor/git-credential-oauth/pull/88)
- Update github/codeql-action action to v4.39.6 by @renovate[bot] in [#87](https://github.com/nicholas-fedor/git-credential-oauth/pull/87)
- Update go module directive to v1.27.5 by @renovate[bot] in [#85](https://github.com/nicholas-fedor/git-credential-oauth/pull/85)
- Update step-security/harden-runner action to v2.24.0 by @renovate[bot] in [#83](https://github.com/nicholas-fedor/git-credential-oauth/pull/83)
- Update sigstore/cosign-installer action to v4.1.4 by @renovate[bot] in [#81](https://github.com/nicholas-fedor/git-credential-oauth/pull/81)
- Update github/codeql-action action to v4.39.5 by @renovate[bot] in [#80](https://github.com/nicholas-fedor/git-credential-oauth/pull/80)
- Update anchore/sbom-action action to v0.24.4 by @renovate[bot] in [#78](https://github.com/nicholas-fedor/git-credential-oauth/pull/78)
- Update github/codeql-action action to v4.39.4 by @renovate[bot] in [#76](https://github.com/nicholas-fedor/git-credential-oauth/pull/76)
- Update ossf/scorecard-action action to v2.6.0 by @renovate[bot] in [#74](https://github.com/nicholas-fedor/git-credential-oauth/pull/74)
- Update step-security/harden-runner action to v2.23.0 by @renovate[bot] in [#72](https://github.com/nicholas-fedor/git-credential-oauth/pull/72)

## [0.1.2] - 2026-11-18

### Chores

- Add tasks that tag the next release by @nicholas-fedor in [#70](https://github.com/nicholas-fedor/git-credential-oauth/pull/70)
- Update actions/setup-go action to v7.1.0 by @renovate[bot] in [#68](https://github.com/nicholas-fedor/git-credential-oauth/pull/68)
- Update go module directive to v1.27.4 by @renovate[bot] in [#66](https://github.com/nicholas-fedor/git-credential-oauth/pull/66)
- Update peter-evans/create-pull-request action to v8.1.3 by @renovate[bot] in [#64](https://github.com/nicholas-fedor/git-credential-oauth/pull/64)
- Update module golang.org/x/text to v0.44.0 by @renovate[bot] in [#62](https://github.com/nicholas-fedor/git-credential-oauth/pull/62)
- Update module golang.org/x/oauth2 to v0.38.0 by @renovate[bot] in [#60](https://github.com/nicholas-fedor/git-credential-oauth/pull/60)
- Update peter-evans/create-pull-request action to v8.1.2 by @renovate[bot] in [#59](https://github.com/nicholas-fedor/git-credential-oauth/pull/59)
- Update step-security/harden-runner action to v2.22.4 by @renovate[bot] in [#57](https://github.com/nicholas-fedor/git-credential-oauth/pull/57)
- Update module github.com/spf13/pflag to v1.1.0 by @renovate[bot] in [#56](https://github.com/nicholas-fedor/git-credential-oauth/pull/56)
- Update github/codeql-action action to v4.39.3 by @renovate[bot] in [#51](https://github.com/nicholas-fedor/git-credential-oauth/pull/51)
- Update sigstore/cosign-installer action to v4.1.3 by @renovate[bot] in [#52](https://github.com/nicholas-fedor/git-credential-oauth/pull/52)
- Update github/codeql-action action to v4.39.2 by @renovate[bot] in [#49](https://github.com/nicholas-fedor/git-credential-oauth/pull/49)
- Update module go.yaml.in/yaml/v3 to v3.0.6 by @renovate[bot] in [#47](https://github.com/nicholas-fedor/git-credential-oauth/pull/47)
- Update step-security/harden-runner action to v2.22.3 by @renovate[bot] in [#45](https://github.com/nicholas-fedor/git-credential-oauth/pull/45)

## [0.1.1] - 2026-10-23

### Chores

- Update securego/gosec action to v2.30.0 by @renovate[bot] in [#43](https://github.com/nicholas-fedor/git-credential-oauth/pull/43)
- Update github/codeql-action action to v4.39.1 by @renovate[bot] in [#41](https://github.com/nicholas-fedor/git-credential-oauth/pull/41)
- Update nicholas-fedor/govulncheck-action action to v1.1.2 by @renovate[bot] in [#40](https://github.com/nicholas-fedor/git-credential-oauth/pull/40)
- Update step-security/harden-runner action to v2.22.2 by @renovate[bot] in [#37](https://github.com/nicholas-fedor/git-credential-oauth/pull/37)
- Update go module directive to v1.27.3 by @renovate[bot] in [#36](https://github.com/nicholas-fedor/git-credential-oauth/pull/36)
- Update github/codeql-action action to v4.39.0 by @renovate[bot] in [#34](https://github.com/nicholas-fedor/git-credential-oauth/pull/34)
- Update module github.com/stretchr/objx to v0.8.0 by @renovate[bot] in [#32](https://github.com/nicholas-fedor/git-credential-oauth/pull/32)
- Update module github.com/stretchr/objx to v0.7.0 by @renovate[bot] in [#30](https://github.com/nicholas-fedor/git-credential-oauth/pull/30)
- Update goreleaser/goreleaser-action action to v7.3.0 by @renovate[bot] in [#27](https://github.com/nicholas-fedor/git-credential-oauth/pull/27)
- Update nicholas-fedor/govulncheck-action action to v1.1.1 by @renovate[bot] in [#26](https://github.com/nicholas-fedor/git-credential-oauth/pull/26)
- Update ossf/scorecard-action action to v2.5.0 by @renovate[bot] in [#24](https://github.com/nicholas-fedor/git-credential-oauth/pull/24)
- Update module golang.org/x/text to v0.43.0 by @renovate[bot] in [#23](https://github.com/nicholas-fedor/git-credential-oauth/pull/23)
- Update nicholas-fedor/govulncheck-action action to v1.1.0 by @renovate[bot] in [#20](https://github.com/nicholas-fedor/git-credential-oauth/pull/20)
- Update nicholas-fedor/actionlint-action action to v1.0.19 by @renovate[bot] in [#19](https://github.com/nicholas-fedor/git-credential-oauth/pull/19)
- Update go module directive to v1.27.2 by @renovate[bot] in [#17](https://github.com/nicholas-fedor/git-credential-oauth/pull/17)
- Update github/codeql-action action to v4.38.3 by @renovate[bot] in [#15](https://github.com/nicholas-fedor/git-credential-oauth/pull/15)
- Update step-security/harden-runner action to v2.22.1 by @renovate[bot] in [#13](https://github.com/nicholas-fedor/git-credential-oauth/pull/13)
- Update actions/upload-artifact action to v7.0.2 by @renovate[bot] in [#11](https://github.com/nicholas-fedor/git-credential-oauth/pull/11)

## [0.1.0] - 2026-10-06

### Added

- Add oauth git credential helper by @nicholas-fedor

### Changed

- Set the arch packager and document arch package coverage by @nicholas-fedor in [#9](https://github.com/nicholas-fedor/git-credential-oauth/pull/9)

### Chores

- Update anchore/sbom-action action to v0.24.3 by @renovate[bot] in [#5](https://github.com/nicholas-fedor/git-credential-oauth/pull/5)
- Update step-security/harden-runner action to v2.22.0 by @renovate[bot] in [#6](https://github.com/nicholas-fedor/git-credential-oauth/pull/6)

### Fixed

- Fix platform assumptions in the browser and git tests by @nicholas-fedor in [#3](https://github.com/nicholas-fedor/git-credential-oauth/pull/3)

### Removed

- Remove docker hub config and scope release secrets by @nicholas-fedor in [#1](https://github.com/nicholas-fedor/git-credential-oauth/pull/1)

### New Contributors

- @github-actions[bot] made their first contribution in [#10](https://github.com/nicholas-fedor/git-credential-oauth/pull/10)
- @nicholas-fedor made their first contribution in [#9](https://github.com/nicholas-fedor/git-credential-oauth/pull/9)
- @renovate[bot] made their first contribution in [#5](https://github.com/nicholas-fedor/git-credential-oauth/pull/5)

## Compare Releases

- [unreleased](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.2.1...HEAD)
- [0.2.1](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.2.0...v0.2.1)
- [0.2.0](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.1.3...v0.2.0)
- [0.1.3](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.1.2...v0.1.3)
- [0.1.2](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.1.1...v0.1.2)
- [0.1.1](https://github.com/nicholas-fedor/git-credential-oauth/compare/v0.1.0...v0.1.1)

<!-- generated by git-cliff -->
