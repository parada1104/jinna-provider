# Design: `jinna-provider`

## 1. Architecture at a glance

The provider is one Go module and one executable with three layers:

```text
CLI (`cmd/jinna` / `internal/cli`) ─┐
                                    ├─ `internal/openproject` client ── HTTPS ── OpenProject APIv3
local MCP stdio (`internal/mcp`) ───┘
             config/auth/errors shared by both boundaries
```

The two front doors must not contain separate HTTP implementations. Both translate input into the same client operation, receive the same raw JSON/error values, and then apply only boundary-specific presentation (CLI tables/exit codes versus MCP JSON-RPC/tool results).

### Proposed package tree

The later implementation should use a small, inspectable tree:

```text
cmd/jinna/main.go                 process entry point and version wiring
internal/config/config.go          env/.env loading, URL normalization, auth mode
internal/openproject/client.go     transport, request/response, href resolution
internal/openproject/endpoints.go  endpoint operations and form workflows
internal/openproject/errors.go     typed API/network/validation errors
internal/cli/cli.go                parser, command dispatch, JSON/table rendering
internal/mcp/server.go             stdio JSON-RPC/MCP lifecycle and tool registry
internal/mcp/tools.go              explicit tool schemas and operation adapters
internal/version/version.go        build-time version, commit, build date
```

Names are illustrative boundaries, not authorization to create files during planning. The public executable name is `jinna`; package-local names use `openproject`, `config`, `cli`, and `mcp` rather than the retired Python package name.

## 2. Naming and repository ownership

### Naming decisions

| Concern | Decision | Rationale |
|---|---|---|
| Repository | `jinna-provider` | Matches this standalone repository and provider role. |
| Go module | `github.com/parada1104/jinna-provider` | Confirmed by the repository remote `git@github.com:parada1104/jinna-provider.git`; imports, docs, and release installs use this path. |
| Binary | `jinna` | Short, stable, works for terminal and MCP configuration; avoids presenting the implementation as only a Python PM CLI. |
| Compatibility command groups | `wp`, `queries`, `time`, `memberships`, etc. | Preserves the Python command grammar and OpenProject terminology. |
| API package | `internal/openproject` | OpenProject APIv3 is the source contract; this is not a generic HTTP proxy. |
| Work-package entity | `work package` in docs, `wp` in commands | Mirrors the reference while acknowledging card/ticket synonyms in user docs. |
| Local MCP mode | `jinna mcp` | Explicitly distinguishes the local direct-API MCP server from OpenProject's remote `/mcp`. |

### Ownership boundaries

| Asset or behavior | Owner | Boundary |
|---|---|---|
| Go source, CLI, local MCP, tests, CI, release archives | `jinna-provider` maintainers | This repository owns implementation and distribution. |
| OpenProject APIv3 paths, HAL semantics, server-side validation | OpenProject project/instance administrators | The provider consumes the contract and must not redefine it. |
| Reference behavior during migration | `/Users/robert/proyectos/nnodes/jinna-client` maintainers | Read-only oracle for this change; no edits or generated files are written there. |
| Official OpenProject `/mcp` server | OpenProject deployment/admin | External integration; this provider does not proxy or configure it. |
| Credentials/tokens | End user and their OpenProject instance | Read from environment or explicit local file; never persisted by provider. |
| Release signing/hosting | `parada1104/jinna-provider` repository maintainers via GitHub Actions/Releases | Publish only after tests/builds/checksums pass and normal PR/release approval; signing is deferred. |

The canonical remote and module ownership are confirmed as `parada1104/jinna-provider`; repository maintainers own the Go module, docs, CI, and GitHub Releases. Publishing still requires the normal PR and explicit release approval.

## 3. Configuration and authentication

### Inputs and precedence

Preserve the existing names:

- `OPENPROJECT_BASE_URL` (required): origin, optionally including `/api/v3`.
- `OPENPROJECT_API_TOKEN` (required): never printed or serialized.
- `OPENPROJECT_AUTH` (optional): `basic` (default) or `bearer`.
- `--env-file PATH` (optional CLI leaf flag): explicit file overrides inherited values.

For parity, load `.env` from the current working directory and then the executable/package directory only when the latter is an intentional documented compatibility feature; explicit `--env-file` has highest precedence. Do not add a dotenv dependency merely for this behavior; a small parser can preserve the reference's accepted `KEY=VALUE`, comments, blank lines, and simple quote stripping.

Normalize `BASE_URL` by removing trailing slash and appending `/api/v3` exactly once. Compute the web origin separately for relative HAL links. Reject missing or unsupported values before making a request, with actionable messages that do not include the token.

### HTTP client defaults

- `Accept: application/hal+json, application/json`.
- `User-Agent: jinna-provider/<version>` (the exact versioned form is implementation-owned; tests must assert the header is present, not a Python product name).
- 60-second default timeout, configurable only if a future requirement adds a documented flag/env value.
- Follow redirects as the Python reference does.
- JSON request bodies set `Content-Type: application/json`.
- Use context cancellation for every request; do not retry writes automatically.

Auth headers are constructed centrally. Basic uses standard base64 for `apikey:<token>`; bearer uses the token value directly. Redaction must cover logs, API/network errors, debug output, and MCP error text.

## 4. Data and error model

### Raw HAL+JSON at the boundary

Use a JSON object representation (`map[string]any` or a small alias) for responses and request payloads. This preserves `_type`, `_links`, `_embedded`, server-added fields, custom fields, and instance-specific form schemas. Helper functions may decode known values (`id`, `lockVersion`, collection elements, validation errors) without replacing the raw response.

`requestJSON` should:

1. Resolve an absolute URL or a path rooted at the API root; resolve HAL-relative links against the web origin.
2. Apply method, headers, query values, and optional JSON body.
3. Return an empty object for a successful empty body/204.
4. Decode a successful response as an object and fail with a typed API error for non-object JSON.
5. For non-2xx, preserve status code, parsed object body if available, `message`, and `errorIdentifier`; preserve a bounded raw-body summary only when safe and redacted.
6. Distinguish transport failures (DNS/TLS/timeout/cancellation) from HTTP/API failures so the CLI can report the correct category and exit non-zero.

No retry policy is part of MVP. A future retry must be opt-in and must never replay a form commit or other write by default.

## 5. Endpoint and pagination strategy

Port methods one-for-one from `explore.md`; keep endpoint path construction in `internal/openproject/endpoints.go`, not in CLI/MCP adapters. Input identifiers remain strings where the Python accepts `str | int`; parse only arguments that the reference requires to be integers.

Collections accept explicit `pageSize` and `offset` with the reference defaults. `filters` is a JSON array encoded as one query value. Membership project filtering must produce the same object shape and encoding as Python. The client returns exactly the requested page and does not silently follow HAL `next` links. A separate iterator may be considered later, but it is not part of the MVP contract.

The workspace-to-project assignee fallback is a compatibility exception: call the workspace path first and call the project path only when the first call returns HTTP 404. Never mask 401, 403, 429, 5xx, network, or cancellation failures by falling back.

## 6. Form-backed writes

### Create sequence

```text
caller -> POST /projects/{project}/work_packages/form {}
       <- form with _embedded.payload and validation metadata
caller -> merge payload + flags + JSON overlay (deep merge `_links` by relation)
caller -> POST same form endpoint with merged payload
       <- validated form, validationErrors, dynamic `_links.commit`
caller -- dry-run? --> return form (no commit)
caller -> resolve `_links.commit.href`; POST embedded payload
       <- created work package
```

Requirements:

- A missing initial payload is an API error.
- CLI fields set the type/project links and optional Markdown description as in Python.
- `--merge-json` must be an object; its scalar/object values win over flags/defaults; `_links` overlays by relation key.
- Validation errors are surfaced with the complete form object available in JSON mode.
- A missing commit link is an API error; never guess `/work_packages` when the server omits or changes it.

### Update sequence

```text
caller -> GET /work_packages/{id}
       <- current object with lockVersion
caller -> build lockVersion + requested fields/links + JSON overlay
caller -> POST /work_packages/{id}/form
       <- validated form, validationErrors, dynamic commit href
caller -- dry-run? --> return form (no PATCH)
caller -> resolve commit href; PATCH with form `_embedded.payload`
       <- updated work package
```

Require `lockVersion`; report an API error if absent. Require a dictionary payload before PATCH. Status can be represented by `--status-id` or `--status-href`, with an explicit href winning only when provided by its corresponding option; JSON overlay still wins on relation/value overlap as in the reference.

## 7. CLI boundary

The CLI owns parsing, validation of command arguments, human-readable tables, JSON serialization, stderr, and process exit codes. It must not own URL construction or duplicate API error parsing.

- `--json` emits the complete raw response and no table decoration.
- Human output follows the reference's command grammar and useful fields but is not a new API contract.
- API/config/transport errors go to stderr and return non-zero; malformed arguments return a usage/configuration code without making a request.
- `--dry-run` is honored only by form-backed writes and must make tests prove no dynamic commit method is called.
- The parser must reject malformed `--filters` (not an array) and `--merge-json` (not an object) before HTTP.
- `jinna mcp` is a distinct command; it must not accidentally run a table command or read MCP bytes from an API endpoint.

The first Go release preserves Python command spellings. Compatibility aliases may be added only when they do not make ambiguous writes; aliases belong in tests and docs.

## 8. MCP boundary

### Transport and lifecycle

`jinna mcp` is a local stdio server implementing the selected MCP protocol version using newline-delimited JSON-RPC messages on stdin/stdout. Diagnostics go to stderr. The server performs initialize/capability negotiation, advertises explicit tools, validates tool arguments, and returns a structured result or protocol error. It must not emit logs or human tables on stdout.

Dependency selection for the implementation must prefer a maintained Go MCP SDK when it supports the required stdio protocol and licensing; otherwise implement only the narrow JSON-RPC/MCP subset required by the contract and document the choice. The choice is a task gate, not a reason to widen the public API.

#### Selected MCP SDK, protocol, and license

The selected dependency is `github.com/modelcontextprotocol/go-sdk v1.4.1`.

| Field | Recorded choice and evidence |
|---|---|
| SDK | `github.com/modelcontextprotocol/go-sdk v1.4.1`, recorded in `go.mod`; the package exposes the existing `NewServer`, typed `AddTool`, `StdioTransport`, and injectable `IOTransport` APIs used by this provider. |
| MCP protocol | `2025-06-18`, supported by v1.4.1; production uses `StdioTransport` and tests use `IOTransport` injection. |
| License | Upstream v1.4.1 documents an Apache-2.0/MIT/CC-BY-4.0 licensing transition. The applicable notice is included in `THIRD_PARTY_NOTICES.md` and release archives. |
| Version rationale | `govulncheck` reports the v1.3.1 SDK advisories fixed in v1.4.0/v1.4.1. v1.4.1 declares Go 1.25.0, so the repository pins Go 1.25.14 through `mise.toml` and release CI. This is the minimum stable SDK release selected for the current security baseline while preserving the tested API surface. |

Evidence: [official v1.4.1 package docs](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk/mcp@v1.4.1), [v1.4.1 source](https://github.com/modelcontextprotocol/go-sdk/tree/v1.4.1/mcp), [v1.4.1 license](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/LICENSE), and the local `govulncheck` evidence recorded in `release-notes.md`. This dependency serves only the local direct-API MCP boundary: it preserves protocol-only stdout, diagnostics on stderr, typed tool registration, and the shared OpenProject client; it does not add or proxy OpenProject's remote `/mcp` endpoint.

### Tool mapping

Expose named tools for every supported client operation, using stable snake_case names derived from the API operation, for example:

- `health`, `projects_list`, `statuses_list`, `types_list`, `users_list`.
- `queries_list`, `query_get`, `query_default`, `priorities_list`, `categories_list`, `versions_list`.
- `work_packages_list`, `work_package_get`, `work_package_activities`, `work_package_available_projects`, `work_package_relation_candidates`, `work_package_available_watchers`, `work_package_revisions`.
- `work_package_watchers_list/add/remove`, `work_package_relations_list/add/remove`.
- `revision_get`, `time_entries_list/get`, `memberships_list`, `render_markdown`.
- `work_package_form_create`, `work_package_create`, `work_package_update`.

Exact tool schema names and MCP SDK types are implementation decisions, but each tool must map to one documented client operation; there is no `request(method,url,body)` tool. Read tools are marked read-only where the protocol supports annotations. Write tools require explicit invocation and retain form validation/dry-run inputs; the server never auto-confirms or retries them.

Tool results contain raw HAL+JSON (including `_embedded.validationErrors` for form tools) and typed error metadata safe for the caller. Authorization headers, tokens, and internal filesystem paths are excluded.

## 9. Official OpenProject MCP comparison and fallback

OpenProject documents a remote MCP endpoint at `https://<instance>/mcp`, with regular API authentication. Personal API tokens are suitable for a local single-user MCP client; shared OAuth uses the `mcp` scope. Administrators may disable the server, customize response format, and disable or rename tools/resources. The official service is therefore an instance-owned integration with its own availability, version, policy, and tool naming.

| Decision point | Official OpenProject MCP | `jinna-provider` direct/local mode |
|---|---|---|
| Endpoint | Remote `/<mcp>` on the instance | Direct `/api/v3` over HTTPS; local `jinna mcp` speaks stdio |
| Owner | OpenProject deployment/admin | `jinna-provider` maintainers for client/CLI/MCP code |
| Auth | API token or shared OAuth; `mcp` scope for OAuth | API-token Basic/Bearer env configuration |
| Tool set | Server-defined, admin-customizable | Explicit endpoint-complete baseline from Python reference |
| Availability | Depends on version, edition/policy, enablement, and client transport | Works wherever APIv3 credentials and network access work |
| Response shape | Official MCP content/structured-content choices | Raw HAL+JSON plus protocol-safe errors |
| Fallback role | Preferred when exposed and sufficient | Deterministic fallback and CLI path; no remote MCP proxy |

Selection policy:

1. For an MCP-capable host, document checking/configuring the official `/mcp` endpoint first when the instance exposes it and the desired tools/auth flow are acceptable.
2. Use `jinna mcp` when the official endpoint is absent, disabled, inaccessible to the selected host, policy-restricted, or missing an operation needed by the reference surface.
3. Use `jinna` CLI/direct API when a terminal, script, CI job, or explicit deterministic request is preferred.
4. Do not probe official MCP and then silently replay a failed write through direct API. A human or calling integration selects the path; errors remain visible.
5. Keep the comparison in versioned docs and record official-server assumptions with links to OpenProject documentation, because server capabilities can evolve independently.

## 10. Distribution and release targets

### Single-binary rationale

Go removes Python, pip, virtualenv, and bootstrap-script prerequisites; one executable can serve terminal users, CI, and stdio MCP hosts. It also permits reproducible cross-compilation and easy checksum verification. The binary is stateless except for environment/explicit local configuration and does not embed credentials.

### Initial targets

Publish archives and checksums for:

- Linux `amd64` and `arm64`.
- macOS `amd64` and `arm64`.
- Windows `amd64`.

Support `go install <resolved-module>/cmd/jinna@<version>` for Go users. GitHub Releases are the initial distribution channel. Homebrew, Scoop, apt, signed installers, and container images are explicitly deferred. Release builds should set version/commit/date via `-ldflags`, use `CGO_ENABLED=0` unless a dependency forces otherwise, include LICENSE/README/configuration docs, and generate SHA-256 checksums. CI must build every target from the same tag and fail on any target error.

## 11. Verification strategy

Strict red-green-refactor is required for later implementation despite the current project being non-runnable:

1. Add a failing test for the narrow behavior.
2. Implement the smallest core/client/CLI/MCP change.
3. Run focused tests and inspect exact request/response evidence.
4. Run the entire `go test ./...`, formatter, static analysis, and cross-build matrix.
5. Refactor only after contract evidence is green.

Mock HTTP transports must assert method, URL path, query values, auth/header behavior, and JSON body. Contract tests should be derived from the 13 Python client-flow tests and add CLI parser/JSON and MCP lifecycle/tool/error coverage. No live OpenProject server or credential is required for unit/contract tests.
