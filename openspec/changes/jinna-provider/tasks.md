# Tasks: `jinna-provider`

## Planning classification and execution rules

- **Requested depth:** Full OpenSpec planning package.
- **Signal depth:** Full: new Go module, compatibility-sensitive HTTP client, CLI, MCP protocol, cross-platform distribution, and migration documentation.
- **Decided depth:** Full.
- **Current phase:** Implementation/publication preparation. Source and packaging work is authorized in this isolated worktree; no commit, push, release, or PR operation is authorized.
- **Repository rule:** All implementation changes belong to `jinna-provider`; `/Users/robert/proyectos/nnodes/jinna-client` is read-only reference material. Do not modify `ai-specs-cli`, `main`, or unrelated paths.
- **TDD rule:** For each behavior task, write a failing focused test, implement the smallest change, run the focused test, then run the relevant package suite before refactoring.
- **Completion rule:** A task is complete only when its stated tests/evidence pass and its acceptance checks are recorded. A green unit suite does not replace cross-build or protocol evidence.

## Dependency graph

```text
P0 repository/module decision
 ├─ P1 config + transport
 │   ├─ P2 read endpoints
 │   ├─ P3 form/write endpoints
 │   │   └─ P4 CLI
 │   └─ P5 MCP
 ├─ P6 contract/fixture matrix (can start after P1; closes with P2-P5)
 └─ P7 docs + official MCP comparison
       └─ P8 CI/release artifacts

P9 full verification and review handoff depends on P2-P8
```

## Phase P0 — repository and module foundation

### [x] P0.1 Resolve ownership, module path, and version policy

- **Goal:** Freeze the canonical Go module path and public naming before any source is created.
- **Read:** `AGENTS.md`, `openspec/config.yaml`, `explore.md`, `design.md`; verify `git rev-parse --show-toplevel`, current branch, `git remote -v`, and `git worktree list`.
- **Implemented:** Canonical module is `github.com/parada1104/jinna-provider`, binary is `jinna`, release metadata is injected from the tagged build, and GitHub Releases are owned by `parada1104` repository maintainers.
- **Tests/evidence:** `git remote -v` confirms `git@github.com:parada1104/jinna-provider.git`; `go.mod`, imports, README, and operator docs use the canonical module. The implementation worktree is `/Users/robert/orca/workspaces/jinna-provider/provider-sdd-plan` on branch `provider-sdd-plan`.
- **Acceptance:** Repository ownership matrix and naming decisions from `design.md` are reflected in implementation planning; no files outside the authorized surfaces are touched.

### [x] P0.2 Bootstrap the Go module and executable skeleton

- **Goal:** Make the previously non-runnable project buildable without adding product behavior.
- **Implemented:** `go.mod`, `cmd/jinna/main.go`, and the version package provide the `jinna` executable and build metadata path for all release targets.
- **Tests/evidence:** `go test ./...`, `go vet ./...`, and the five-target package build pass; the extracted macOS arm64 binary runs `jinna version` without Python, pip, or a venv.
- **Acceptance:** `go test ./...` is runnable; version/build metadata has no credentials or absolute local paths; dependency choice is documented.

## Phase P1 — shared configuration, HTTP, and error transport

### [x] P1.1 Port configuration and `.env` precedence

- **Goal:** Preserve required environment names, auth modes, base URL normalization, and explicit-file precedence.
- **Implement later:** `internal/config/config.go` with `OPENPROJECT_BASE_URL`, `OPENPROJECT_API_TOKEN`, `OPENPROJECT_AUTH`, current-directory `.env`, executable/package-directory `.env` compatibility behavior, and `--env-file` override input. Keep token values out of errors/logs.
- **Tests first:** Missing base/token, invalid auth, default basic, bearer, quote/comment parsing, precedence, base URL with/without `/api/v3`, and token-redaction tests.
- **Acceptance:** Tests prove exactly one API suffix, separate web origin, correct failure before HTTP, and no token output.

### [x] P1.2 Port request transport and HAL link resolution

- **Goal:** Match HTTP/header/timeout/redirect/body/empty-body behavior.
- **Implement later:** `internal/openproject/client.go` request helper and `resolveHref`; context-aware `http.Client`; `Accept`, versioned user-agent, content type, auth, redirect, and timeout handling.
- **Tests first:** Absolute/relative href resolution, Basic header base64, Bearer header, request JSON body/content type, query encoding, redirect behavior, context cancellation, 204 empty object, non-object success rejection.
- **Acceptance:** Mock transport assertions prove exact URL/method/headers/body, with no duplicate API root and no automatic write retries.

### [x] P1.3 Implement typed API, transport, and validation errors

- **Goal:** Preserve status, body, message, identifier, and error category across CLI/MCP.
- **Implement later:** `internal/openproject/errors.go`; safe redaction and bounded diagnostics for API, transport, configuration, argument, and protocol errors.
- **Tests first:** 401 with message/identifier, 404 JSON, non-JSON error body, 5xx, network timeout, cancellation, malformed success JSON, missing form payload/link, and redaction.
- **Acceptance:** CLI/MCP can distinguish categories; no error path includes an authorization header or token.

## Phase P2 — endpoint-by-endpoint read client

### [x] P2.1 Implement lookup and project endpoints

- **Goal:** Port the first inventory group without lossy response models.
- **Implement later:** `get_me`, `list_projects`, `list_statuses`, `list_types_for_project`, project assignees/fallback, queries/list/get/default, priorities, categories, versions.
- **Tests first:** Map to `TestResolveHref`, `TestListAvailableAssigneesForProject`, `TestAssigneeWorkspace404ProjectFallback`, `TestQueriesAndLookupEndpoints`, plus explicit non-404 fallback refusal.
- **Acceptance:** Every method has exact path/query test; fallback makes exactly one project attempt only after workspace 404; raw fields survive.

### [x] P2.2 Implement work-package read and availability endpoints

- **Goal:** Port work-package retrieval, collections, availability, activities, and revisions.
- **Implement later:** `list_work_packages`, `get_work_package`, activities, available projects, relation candidates, available watchers, revisions, `get_revision`.
- **Tests first:** Map to `TestAvailabilityAndRevisionEndpoints`, `TestRevisionNotFoundAPIError`, and new work-package filter/pagination tests.
- **Acceptance:** Defaults are 50/30/1 as in the reference; filters are JSON-encoded; `lockVersion`, links, and unknown fields are retained.

### [x] P2.3 Implement collaboration, time, memberships, and rendering endpoints

- **Goal:** Port watchers, relations, time entries, memberships, and Markdown rendering.
- **Implement later:** All watcher/relation list/add/remove methods, time list/get, memberships list with project filter, render markdown.
- **Tests first:** Map to `TestWorkPackageCollaborationEndpoints` and `TestTimeMembershipsRenderEndpoints`; assert 204 returns `{}` and relation body link shape.
- **Acceptance:** Every inventory row has a request-shape test; delete success never attempts JSON decode of an empty body.

## Phase P3 — form-backed writes

### [x] P3.1 Implement JSON overlay and form helpers

- **Goal:** Reproduce deep merge and form validation primitives before public create/update methods.
- **Implement later:** Generic object parsing, `_links` relation-key merge, `validationErrors` extraction, commit-link resolution, and safe form error construction.
- **Tests first:** Port `TestCreateMergeOverlayAndLinks`; add nested `_links` preservation, scalar override, invalid overlay, missing payload, validation errors, and missing commit link cases.
- **Acceptance:** Merge order is server payload + flags then JSON overlay; JSON wins; `_links` is relation-wise merged; no guessed commit path exists.

### [x] P3.2 Implement create workflow

- **Goal:** Preserve bootstrap form → validation form → dynamic POST commit and dry-run.
- **Implement later:** `get_create_work_package_form` and `create_work_package` in `internal/openproject/endpoints.go`.
- **Tests first:** Port `TestCreateWorkPackageFormCommitFlow`; add dry-run/no-commit and validation-error cases; assert Markdown description shape and type/project links.
- **Acceptance:** Exact sequence and bodies match the reference; dry-run returns validation form and never commits; dynamic HAL link is used.

### [x] P3.3 Implement update workflow

- **Goal:** Preserve GET lockVersion → validation form → dynamic PATCH commit and dry-run.
- **Implement later:** `update_work_package`, status id/href handling, lockVersion requirement, embedded payload check.
- **Tests first:** Port `TestUpdateWorkPackageFormCommitFlow` and `TestUpdateDryRunSkipsCommit`; add missing-lock, missing-payload/link, validation-error, status precedence cases.
- **Acceptance:** PATCH uses server-provided commit href and embedded payload; dry-run never PATCHes; absent lockVersion fails before form.

## Phase P4 — CLI boundary

### [x] P4.1 Build parser and configuration wiring

- **Goal:** Reproduce command spelling, options, and pre-request validation.
- **Implement later:** `internal/cli/cli.go`; preserve leaf `--json`/`--env-file`, group/verb grammar, numeric/string argument expectations, filters and merge-json validation.
- **Tests first:** Add parser contract tests for every command group from `explore.md`, malformed filters/overlay, required flags, and `--env-file` precedence.
- **Acceptance:** All listed Python commands parse; malformed JSON exits before HTTP; no command owns endpoint URL construction.

### [x] P4.2 Add JSON/table rendering and exit behavior

- **Goal:** Keep raw JSON complete while retaining useful human output.
- **Implement later:** Generic JSON encoder, collection/table helpers, stderr error renderer, stable non-zero exit categories.
- **Tests first:** `--json` unknown-field preservation, collection output, empty 204 output, stderr/non-zero API/config/network errors, token redaction, and dry-run output.
- **Acceptance:** JSON mode is machine-readable with no prefixes; tables do not alter client responses; errors never appear as successful stdout.

## Phase P5 — local MCP boundary

### [x] P5.1 Choose and pin MCP protocol implementation

- **Goal:** Select a maintained Go MCP SDK if it supports required stdio lifecycle and license; otherwise specify a narrow implementation.
- **Implement later:** Record dependency/version and protocol version in design/release docs; do not add arbitrary transport or tool surface.
- **Tests/evidence:** Build a minimal initialize/tools-list exchange fixture; verify stdout contains protocol only and diagnostics go stderr.
- **Acceptance:** Choice is reproducible, license-compatible, and does not duplicate HTTP/client logic.

### [x] P5.2 Implement MCP lifecycle and explicit tool registry

- **Goal:** Expose stable named tools mapped one-to-one to client operations.
- **Implement later:** `internal/mcp/server.go` and `internal/mcp/tools.go`; initialize, capability negotiation, tools/list, typed argument validation, tools/call, protocol errors.
- **Tests first:** Initialize, list tools, unknown tool, invalid args, malformed JSON-RPC, concurrent request handling policy, and stdout/stderr isolation.
- **Acceptance:** Every inventory operation has a documented tool or explicit reason for omission; no arbitrary URL/shell/file/token tool exists.

### [x] P5.3 Wire MCP tools to shared client and write safeguards

- **Goal:** Ensure MCP uses exact endpoint/form methods and never silently retries or switches protocols.
- **Implement later:** Read/write adapters, raw HAL result encoding, validation error mapping, read-only annotations where protocol supports them.
- **Tests first:** `work_package_get` request parity, form create/update dry-run, validation/API error preservation, write no-retry, token redaction, and arbitrary URL rejection.
- **Acceptance:** A tool call produces the same HTTP request and raw response as its CLI/client counterpart; no remote `/mcp` call is made by `jinna mcp`.

## Phase P6 — compatibility and fixture matrix

### [x] P6.1 Complete Python-to-Go contract matrix

- **Goal:** Ensure no method, command, or Python flow is forgotten.
- **Implement later:** A checked-in test/fixture matrix under the implementation repository (not this planning phase), linking every `client.py` method and the 13 `test_client_flows.py` tests to Go tests.
- **Tests/evidence:** Automated inventory check fails when an endpoint row has no test; verify all `test_venv_utils.py` cases are intentionally replaced by binary smoke tests or marked obsolete.
- **Acceptance:** Every endpoint table row in `explore.md` maps to a client test and at least one CLI or MCP path; no Python venv helper is ported.

### [x] P6.2 Add OpenProject-compatible fixture and schema checks

- **Goal:** Validate HAL links, collection envelopes, form schemas, custom fields, and unknown-field preservation without live credentials.
- **Implement later:** Mock HTTP fixture helpers based on the reference responses and optional documented `/api/v3/spec.json`/form-dump examples.
- **Tests/evidence:** Fixtures cover 204, error identifiers, validation errors, dynamic commit links, custom/unknown fields, pagination filters, and both auth modes.
- **Acceptance:** Tests remain deterministic and do not embed tokens or require a networked OpenProject instance.

## Phase P7 — documentation and official MCP comparison

### [x] P7.1 Write CLI migration and operations documentation

- **Goal:** Explain installation, env/auth setup, command mapping, raw JSON, form dry-run, filters, errors, and migration from Python.
- **Implement later:** Repository README and operator/agent docs, with examples that use placeholders only.
- **Tests/evidence:** Link-check or docs review confirms every command and option is represented; examples do not log secrets.
- **Acceptance:** A Python user can map every reference command to `jinna`; unsupported/non-goal operations are explicit.

### [x] P7.2 Write official MCP comparison/fallback guide

- **Goal:** Make integration selection explicit and safe.
- **Implement later:** Document official `/<mcp>` endpoint, API-token/OAuth (`mcp` scope) choices, admin enablement/customization, direct API, and local `jinna mcp` fallback. Cite OpenProject documentation URLs.
- **Tests/evidence:** Docs review verifies no claim that local tools equal admin-customized official tools and no instruction to auto-replay failed writes.
- **Acceptance:** The guide clearly states when official MCP is preferred, when direct/local fallback is used, and that protocol selection is operator-controlled.

## Phase P8 — CI and release targets

### [x] P8.1 Add quality gates

- **Goal:** Make correctness reproducible on pull requests.
- **Implemented:** `.github/workflows/quality.yml` runs with the pinned Go 1.25.14 toolchain and covers `go test ./...`, `gofmt`, `go vet`, staticcheck, race-enabled tests on Linux, `go mod verify`, govulncheck, and high-confidence secret scanning with read-only permissions and pinned actions.
- **Tests/evidence:** Local test, format, vet, staticcheck, module-integrity, secret, and vulnerability checks pass after upgrading the standard library baseline, MCP SDK to v1.4.1, and `x/sys` to v0.44.0. The first hosted CI run remains pending.
- **Acceptance:** The repository is runnable and tests need no Python or live credentials; release eligibility is not blocked by known reachable advisories in the selected baseline.

### [x] P8.2 Add cross-build and release packaging

- **Goal:** Publish one binary for every initial target with checksums and metadata.
- **Implemented:** `.github/workflows/release.yml` invokes `scripts/package-release.sh` for Linux amd64/arm64, macOS amd64/arm64, and Windows amd64. Archives contain the binary, `LICENSE`, `THIRD_PARTY_NOTICES.md`, README, operator docs, and a sorted `SHA256SUMS`; `RELEASE.json` records version/commit/date; ldflags set the same metadata in `jinna version`.
- **Tests/evidence:** Local package verification built all five targets, inspected archive contents including third-party notices, validated every checksum, ran the extracted macOS arm64 `jinna version`, produced byte-identical archives from repeated builds with the same metadata, and successfully ran `go install github.com/parada1104/jinna-provider/cmd/jinna` locally. The workflow publishes only after the complete package job succeeds and uses no Homebrew/Scoop/apt/container packaging.
- **Acceptance:** The script stages output privately and atomically swaps it into place only after target/checksum validation; a failed target or checksum exits before publication. A live tagged GitHub Release and `go install` network test remain pending.

## Phase P9 — full verification and handoff

### [ ] P9.1 Run full implementation verification

- **Depends on:** P2-P8.
- **Run:** `go test ./...`; formatter check; vet/static analysis; protocol fixtures; cross-build matrix; checksum/archive inspection; docs/link checks.
- **Review:** Compare implementation against every requirement/scenario in `specs/jinna-provider/spec.md` and every endpoint/test row in `explore.md`. Confirm no reference repository or unrelated file changed.
- **Acceptance:** All checks are green, evidence is recorded, and unresolved decisions (module path, MCP SDK/protocol version, release ownership) are closed before review.

### [ ] P9.2 Prepare review handoff

- **Depends on:** P9.1.
- **Record:** Compatibility matrix, target artifact list, official MCP fallback decision, known API-version limitations, and rollback instructions.
- **Acceptance:** Reviewers can evaluate the change without reconstructing Python behavior from chat; implementation and release remain subject to normal PR policy.

## Decision status before review

1. **Canonical module path — resolved:** `github.com/parada1104/jinna-provider`, confirmed by the GitHub remote and used by all imports/docs.
2. **MCP SDK/protocol — resolved for this candidate:** `github.com/modelcontextprotocol/go-sdk v1.4.1`, protocol `2025-06-18`, with Go 1.25.14 and upstream licensing notices recorded in the repository; govulncheck is clean for the selected dependency baseline.
3. **Executable-directory `.env` — resolved:** retained as documented compatibility behavior and covered by config tests.
4. **MCP tool naming/version — resolved:** explicit snake_case names and SDK lifecycle are covered by MCP registry/protocol tests.
5. **Release owner/channel — resolved:** `parada1104/jinna-provider` maintainers own GitHub Releases; archives, checksums, and `go install` are MVP distribution. Signing remains deferred and requires a separate maintainer decision.

## Forbidden work in this planning session

The earlier planning-only prohibition is superseded by the explicitly authorized implementation task. Do not modify `ai-specs-cli`, `/Users/robert/proyectos/nnodes/jinna-client`, `main`, or unrelated worktrees; do not create commits, push, releases, or PRs from this task.
