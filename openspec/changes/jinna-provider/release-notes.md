# Publication and release notes

Date: 2026-09-09
Status: Reviewable first GitHub release candidate; commits are pushed to `provider-sdd-plan`, but no pull request or release has been created yet.

## Ownership and distribution decisions

- Canonical repository: `https://github.com/parada1104/jinna-provider`.
- Canonical Go module: `github.com/parada1104/jinna-provider`; the module, source imports, installation examples, and release workflow all use this path.
- Binary name: `jinna`.
- Release owner: `parada1104/jinna-provider` repository maintainers through GitHub Actions and GitHub Releases.
- Initial distribution: versioned GitHub Release archives, SHA-256 manifest, and `go install`; no Homebrew, Scoop, apt, container, or signed-installer packaging.
- Release signing is not enabled by this change and requires a separate maintainer decision.

## Implemented publication work

- Added `LICENSE` with the MIT terms.
- Added pinned, least-privilege quality gates for format, module integrity, tests, race tests, vet, staticcheck, govulncheck, and high-confidence secret scanning.
- Added a pinned-action release workflow. It builds Linux amd64/arm64, macOS amd64/arm64, and Windows amd64 from one tagged source revision.
- Added `scripts/package-release.sh`. It injects version, commit, and UTC build date metadata, includes the binary/license/docs, emits `SHA256SUMS` and `RELEASE.json`, validates every target/checksum, and atomically publishes the staged output directory only after validation.
- Replaced all legacy Bitbucket module/import/install references with the canonical GitHub path.

## Evidence captured

- PASS: `gofmt -w ./cmd ./internal ./tests`; formatter check clean.
- PASS: `go test ./...`.
- PASS: `go test -race ./...`.
- PASS: `go vet ./...`.
- PASS: `go run honnef.co/go/tools/cmd/staticcheck@v0.6.1 ./...` after removing an unused test fixture field.
- PASS: `./scripts/check-secrets.sh`.
- PASS: Manual documentation review found the command inventory, official MCP fallback policy, canonical GitHub module, release URL, and token-safe examples consistent across README and `docs/`.
- PASS: `./scripts/package-release.sh /tmp/jinna-release-check v0.1.0 3b3ea51 2026-01-01T00:00:00Z 1767225600`; all five archive targets were present, archive contents were inspected, and `sha256sum -c SHA256SUMS` passed.
- PASS: extracted macOS arm64 archive ran `jinna version` and reported version, commit, and build date without credentials or local paths.
- PASS: `GOBIN=/tmp/jinna-go-install go install github.com/parada1104/jinna-provider/cmd/jinna` built and ran the canonical module path locally; a tagged remote install remains pending because the new public repository has no remote refs yet.
- PASS: running the package script twice with identical metadata produced byte-identical archives and manifests.

## Open release gate

- PASS: `go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...` reports no vulnerabilities with Go 1.25.14, `github.com/modelcontextprotocol/go-sdk v1.4.1`, and `golang.org/x/sys v0.44.0`.
- PASS: the project pins Go 1.25.14 in `mise.toml` and both quality/release workflows; the SDK licensing transition is disclosed in `THIRD_PARTY_NOTICES.md` and included in release archives.
- PENDING: first GitHub Actions run, `go install github.com/parada1104/jinna-provider/cmd/jinna@<tag>` network validation, and an actual GitHub Release. The branch is now available remotely; tagging remains the next delivery action.
- No live OpenProject credentials were used or required.
