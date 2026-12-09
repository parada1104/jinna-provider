# Specification: `jinna-provider`

## Status and scope

This specification defines the Full change implementation and release candidate. It is normative for the Go client, CLI, local MCP server, and release artifacts described in `proposal.md` and `design.md`. Current evidence and any remaining release gate are recorded in `release-notes.md`.

The provider MUST preserve the Python reference's endpoint behavior first; new abstractions MUST NOT remove raw HAL+JSON fields or bypass server-side form validation.

## Requirement 1: Configuration and authentication

The provider MUST load `OPENPROJECT_BASE_URL` and `OPENPROJECT_API_TOKEN`, default `OPENPROJECT_AUTH` to `basic`, and accept only `basic` or `bearer`. It MUST normalize a base URL with or without `/api/v3` to exactly one API root and MUST retain a separate web origin for relative HAL links.

The provider MUST load local `.env` values with the documented precedence and MUST give explicit `--env-file` values highest precedence. It MUST NOT print or persist the token.

### Scenario 1.1: Basic API-token auth

- **Given** `OPENPROJECT_BASE_URL=https://op.example.test`, a token, and no `OPENPROJECT_AUTH`
- **When** a client request is made
- **Then** the request uses `Authorization: Basic <base64("apikey:<token>")>`
- **And** the URL is rooted at `https://op.example.test/api/v3`

### Scenario 1.2: Bearer auth and base-root input

- **Given** `OPENPROJECT_BASE_URL=https://op.example.test/api/v3` and `OPENPROJECT_AUTH=bearer`
- **When** a request targets `/users/me`
- **Then** the request uses `Authorization: Bearer <token>`
- **And** the path is exactly `/api/v3/users/me`, without a duplicated API suffix

### Scenario 1.3: Invalid configuration

- **Given** a missing base URL, missing token, or unsupported auth value
- **When** a CLI or MCP process starts a client
- **Then** it fails before making an HTTP request
- **And** the diagnostic identifies the missing/invalid setting without exposing the token

## Requirement 2: HTTP, HAL+JSON, and errors

The client MUST send `Accept: application/hal+json, application/json`, a versioned provider user-agent, and `Content-Type: application/json` when a JSON body is present. It MUST follow redirects and use a 60-second default timeout. Every request MUST be cancellable by context.

The client MUST preserve raw object-shaped JSON, including unknown fields, `_type`, `_links`, `_embedded`, custom fields, and server-provided form schemas. A successful empty body MUST return `{}`. A successful non-object JSON body MUST return a typed API error.

For non-2xx responses, the client MUST preserve HTTP status, parsed object body when available, `message`, and `errorIdentifier`. Transport errors MUST remain distinguishable from HTTP/API errors. No error or diagnostic may include an authorization token.

### Scenario 2.1: Relative and absolute HAL links

- **Given** a client configured for `https://op.example.test`
- **When** `resolveHref("/api/v3/projects/1")` is called
- **Then** it returns `https://op.example.test/api/v3/projects/1`
- **And when** `resolveHref("https://other.example/api/v3/x")` is called, it preserves the absolute URL unchanged

### Scenario 2.2: API error details

- **Given** a 401 response with an object containing `message` and `errorIdentifier`
- **When** `get_me` receives the response
- **Then** it returns an API error with status 401 and both details available to CLI/MCP callers
- **And** the CLI exits non-zero and writes the error to stderr

### Scenario 2.3: Empty successful response

- **Given** a successful HTTP 204 response
- **When** a watcher or relation delete operation completes
- **Then** the client returns an empty object rather than attempting to decode an absent body

## Requirement 3: Collections and pagination

The client MUST implement OpenProject collection parameters as `pageSize`, `offset`, and JSON-encoded `filters`. It MUST use the defaults in the endpoint inventory and MUST return one requested page without hidden auto-pagination.

### Scenario 3.1: Page and filter encoding

- **Given** `wp list --project 1 --page-size 25 --offset 2 --filters '[{"status_id":{"operator":"o","values":["1"]}}]'`
- **When** the command invokes the client
- **Then** the request is `GET /api/v3/projects/1/work_packages`
- **And** the query includes `pageSize=25`, `offset=2`, and the JSON filter as one encoded value
- **And** the returned collection is printed unchanged under `--json`

### Scenario 3.2: Membership project filter

- **Given** `memberships list --project demo`
- **When** the client builds the request
- **Then** it sends the equivalent of `[ {"project": {"operator": "=", "values": ["demo"]}} ]` as the `filters` value
- **And** it does not add a second client-side filtering pass

## Requirement 4: Endpoint-complete API client

The provider MUST port each operation below with the listed method/path and preserve the response object. Input identifiers MAY be strings where the Python reference accepts `str | int`.

| Operation | HTTP contract |
|---|---|
| `get_me` | `GET /users/me` |
| `list_projects` | `GET /projects?pageSize&offset` |
| `list_statuses` | `GET /statuses` |
| `list_types_for_project` | `GET /projects/{project}/types` |
| assignee methods | `GET /workspaces/{id}/available_assignees`, then project path only after 404 |
| `list_work_packages` | `GET /projects/{project}/work_packages?pageSize&offset&filters` |
| `get_work_package` | `GET /work_packages/{id}` |
| query methods | global/project `GET /queries`, `GET /projects/{project}/queries`, `GET /queries/{id}`, and corresponding `/default` paths |
| project lookups | `GET /priorities`, `/projects/{project}/categories`, `/projects/{project}/versions` |
| work-package availability | `GET /work_packages/{id}/activities`, `/available_projects`, `/available_relation_candidates`, `/available_watchers`, `/revisions` with page args |
| revision | `GET /revisions/{id}` |
| watchers | `GET/POST/DELETE /work_packages/{id}/watchers[/{user}]` |
| relations | `GET /relations?filters=[{"involved":{"operator":"=","values":["{id}"]}}]`, `POST /work_packages/{id}/relations`, `DELETE /relations/{id}` |
| time | `GET /time_entries`, `GET /time_entries/{id}` |
| memberships | `GET /memberships?pageSize&offset&filters` |

The implementation MUST preserve the exact assignee fallback rule: a workspace 404 permits one project retry; every other failure propagates.

### Scenario 4.1: Assignee fallback

- **Given** the workspace assignee endpoint returns 404 and the project endpoint returns a collection
- **When** `users list --project 1` runs
- **Then** the client calls workspace first, project second, and returns the project collection

### Scenario 4.2: Non-404 fallback refusal

- **Given** the workspace endpoint returns 403 or 500
- **When** `users list --project 1` runs
- **Then** the client does not call the project endpoint
- **And** it returns the original API error

## Requirement 5: Form-backed create and update

The client MUST implement the Python form workflows rather than writing directly to guessed resource paths.

Create MUST:

1. POST an empty object to `/projects/{project}/work_packages/form` to obtain the server payload.
2. Merge type/project links, subject, optional Markdown description, and `--merge-json` into that payload; `_links` MUST merge by relation key.
3. POST the merged payload to the same form endpoint.
4. Surface `_embedded.validationErrors` and missing payload/commit links as API errors.
5. Return the form and make no commit when `dry-run` is set.
6. Otherwise resolve `_links.commit.href` and POST the embedded payload using the server-provided link.

Update MUST:

1. GET `/work_packages/{id}` and require `lockVersion`.
2. Build the requested fields/links, including status id or status href, and apply the JSON overlay.
3. POST `/work_packages/{id}/form`.
4. Surface validation errors and missing embedded commit payload/link.
5. Return the form and make no PATCH when `dry-run` is set.
6. Otherwise resolve the dynamic commit href and PATCH its embedded payload.

### Scenario 5.1: Create validates before commit

- **Given** a valid project, type, subject, and a server form response with a commit link
- **When** `wp create` runs without `--dry-run`
- **Then** the request sequence is bootstrap form, validation form, dynamic POST commit
- **And** the final response is the created work package

### Scenario 5.2: Create dry-run

- **Given** the validation form returns no validation errors
- **When** `wp create --dry-run` runs
- **Then** it returns the form response
- **And** it MUST NOT call the commit link

### Scenario 5.3: Update lock and dynamic PATCH

- **Given** `GET /work_packages/5` returns `lockVersion=3` and the form returns a dynamic PATCH commit link
- **When** `wp update 5 --subject New` runs
- **Then** the form request contains `lockVersion=3` and the subject
- **And** the final request is PATCH to the returned link, not a guessed path

### Scenario 5.4: JSON overlay precedence

- **Given** a CLI subject and `--merge-json '{"subject":"from-json","_links":{"status":{"href":"/api/v3/statuses/7"}}}'`
- **When** a create or update payload is built
- **Then** the JSON subject wins
- **And** the status relation is added without discarding type/project links

## Requirement 6: CLI compatibility boundary

The `jinna` binary MUST preserve the command grammar in `explore.md`: health/whoami; project/status/type/user/query/priority/category/version lookups; time/membership/revision operations; work-package list/show/availability/revision/watchers/relations/form-dump/create/update.

Leaf commands MUST support `--json` and `--env-file`. Mutating work-package commands MUST support `--merge-json` and `--dry-run`. Invalid JSON argument shapes MUST fail before HTTP. Human-readable output MAY be concise but MUST not alter the core response.

### Scenario 6.1: Raw JSON output

- **Given** `wp show 42 --json` succeeds with unknown HAL fields
- **When** the command completes
- **Then** stdout is the complete JSON object, including unknown fields
- **And** no table prefix or credential appears in stdout

### Scenario 6.2: Argument validation

- **Given** `--filters` is a JSON object instead of an array or `--merge-json` is a scalar
- **When** the command is parsed
- **Then** it returns a usage error without making a network request

## Requirement 7: Local MCP boundary

`jinna mcp` MUST run a local stdio MCP server and MUST use the same config, HTTP client, endpoint operations, and errors as the CLI. It MUST implement initialize/capability negotiation, tool listing, argument validation, and tool calls with protocol-safe responses. Logs/diagnostics MUST go to stderr; stdout MUST contain only protocol messages.

The server MUST advertise explicit named tools for the operations in Requirement 4 and form workflows in Requirement 5. It MUST NOT expose arbitrary URL, arbitrary method/body, shell, file, or token-inspection tools. Read tools SHOULD be marked read-only when supported by the protocol; write tools MUST require an explicit call and MUST never be silently retried or auto-confirmed.

### Scenario 7.1: MCP read call

- **Given** an initialized stdio MCP session and valid API-token configuration
- **When** the caller invokes `work_package_get` with id 42
- **Then** the server calls the same `get_work_package` operation as the CLI
- **And** it returns raw HAL+JSON in the tool result
- **And** stdout contains no human-readable table output

### Scenario 7.2: MCP write validation

- **Given** a caller invokes `work_package_update` with a malformed argument or a server validation error
- **When** the tool call is processed
- **Then** the server returns a bounded protocol/API error
- **And** it does not retry or issue a guessed PATCH
- **And** credentials are absent from the error

### Scenario 7.3: MCP server isolation

- **Given** a request argument contains an arbitrary URL or shell command
- **When** the tool registry validates it
- **Then** no arbitrary HTTP or process execution occurs
- **And** the request is rejected as an unknown/invalid tool argument

## Requirement 8: Official MCP comparison and fallback

Versioned documentation MUST explain OpenProject's official `/mcp` endpoint, its API-token/OAuth authentication choices, administrative enablement/customization, and the direct API/local MCP alternative. The provider MUST NOT proxy or silently switch a failed official write to direct API.

### Scenario 8.1: Official endpoint preferred when usable

- **Given** an OpenProject instance exposes `/mcp`, the selected MCP host supports its transport, and the required tool is available
- **When** an operator configures an integration
- **Then** documentation recommends the official endpoint first
- **And** the operator can configure it independently of the `jinna` binary

### Scenario 8.2: Direct fallback

- **Given** the official endpoint is absent, disabled, inaccessible, restricted, or missing a required operation
- **When** an operator needs CLI or local MCP access
- **Then** documentation directs them to `jinna` direct API or `jinna mcp`
- **And** the provider uses APIv3 directly without pretending to be the official server

## Requirement 9: Single-binary distribution and release targets

The provider MUST build as one versioned Go executable without a Python runtime or venv bootstrap. Initial release artifacts MUST cover Linux amd64/arm64, macOS amd64/arm64, and Windows amd64, include checksums and version metadata, and be installable via `go install` using the resolved module path. Release automation MUST fail when any target or checksum is missing.

### Scenario 9.1: Target artifact completeness

- **Given** a version tag is built in CI
- **When** the release job completes
- **Then** five target combinations have archives and SHA-256 entries
- **And** each archive contains the `jinna` binary and required license/docs
- **And** no archive requires Python or a runtime download

### Scenario 9.2: Version diagnostics

- **Given** a released binary
- **When** `jinna version` (or the documented version mechanism) runs
- **Then** it reports release version and build metadata
- **And** it does not report credentials or local absolute paths

## Requirement 10: Verification and ownership

Later implementation MUST add tests before behavior changes and MUST run `go test ./...`, formatting, static analysis, and cross-build checks. HTTP tests MUST assert exact methods, paths, query parameters, auth/header behavior, bodies, dynamic-link handling, and no-commit dry-run behavior.

The provider repository owns all Go code, tests, docs, CI, and release automation. The Python repository remains read-only reference material for this change. No implementation task may modify `ai-specs-cli`, the Python repository, `main`, or files outside the provider change's authorized worktree.

### Scenario 10.1: Reference compatibility gate

- **Given** the mapped Go tests corresponding to all 13 Python client-flow tests pass, plus CLI/MCP/release tests
- **When** the full verification command runs
- **Then** `go test ./...` passes and no untested endpoint from `explore.md` remains
- **And** the implementation is eligible for review, subject to normal repository policy.
