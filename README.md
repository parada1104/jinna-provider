# jinna-provider

`jinna-provider` is a single Go executable, `jinna`, for OpenProject APIv3. It is the direct-API successor and migration target for the Python `jinna-pm` command: the CLI and the local MCP server share one HAL+JSON client, preserve instance-specific fields and links, and do not require Python, pip, or a virtual environment.

There are two deliberately separate MCP choices:

- **Official OpenProject MCP**: the remote `https://<instance>/mcp` endpoint, preferred when the running deployment exposes it and its transport, authentication, policy, and tool set work for the selected host.
- **Local `jinna mcp`**: a stdio server that calls OpenProject APIv3 directly. Use it as the deterministic fallback when official MCP is absent, disabled, restricted, inaccessible to the host, or missing a required operation.

The two paths are never automatically proxied or substituted, especially after a failed write. See [`docs/mcp.md`](docs/mcp.md) for the selection rule and security boundary.

## Quick path

### 1. Install the binary

For a local source build (no network or credentials are needed after the source and Go toolchain are available):

```bash
go build -o ./bin/jinna ./cmd/jinna
./bin/jinna version
```

The initial release targets Linux `amd64`/`arm64`, macOS `amd64`/`arm64`, and Windows `amd64`. Release archives include the binary, documentation, license, and SHA-256 checksums. Tagged releases are published at [github.com/parada1104/jinna-provider/releases](https://github.com/parada1104/jinna-provider/releases). Go users can install the public module:

```bash
go install github.com/parada1104/jinna-provider/cmd/jinna@v0.1.0
```

Use a release archive or module version approved by your repository administrator; do not assume that an unpublished tag or a guessed mirror exists. Installation and checksum guidance is in [`docs/operations.md`](docs/operations.md).

### 2. Configure OpenProject

Set the required instance URL and API token. The authentication mode defaults to Basic API-token authentication.

```bash
export OPENPROJECT_BASE_URL="https://openproject.example.test"
export OPENPROJECT_API_TOKEN="<token>"
# Optional: OPENPROJECT_AUTH=bearer
```

The token is never intended for command output, logs, JSON responses, or repository files. Prefer a shell secret store or a local file with restrictive permissions; do not commit `.env` files.

### 3. Verify the connection

```bash
jinna health --json
```

`--json` prints the complete raw object. Without it, the CLI prints a concise human-readable summary. A failed configuration, API request, or network request writes a diagnostic to stderr and exits non-zero.

### 4. Continue by use case

- Operator setup and the complete command map: [`docs/operations.md`](docs/operations.md)
- Migration from `jinna-pm`: [`docs/migration.md`](docs/migration.md)
- Official MCP versus local direct API/MCP: [`docs/mcp.md`](docs/mcp.md)

## Configuration

| Variable/option | Required | Meaning |
|---|---:|---|
| `OPENPROJECT_BASE_URL` | Yes | Absolute `http`/`https` instance URL, optionally ending in `/api/v3`. The client normalizes exactly one APIv3 suffix. |
| `OPENPROJECT_API_TOKEN` | Yes | API token. Basic mode sends it as the password for the literal user `apikey`; bearer mode sends it as a bearer token. |
| `OPENPROJECT_AUTH` | No | `basic` (default) or `bearer`; values are case-insensitive. |
| `--env-file PATH` | No | Explicit dotenv file. It is loaded last and overrides inherited values and implicit dotenv files. It is available on CLI leaf commands and `jinna mcp`. |

The normalized API root is `<origin>/api/v3`; relative HAL links are resolved against the web origin. Do not include URL credentials, a query, or a fragment in `OPENPROJECT_BASE_URL`.

### Dotenv precedence

The loader reads process environment values first, then uses an implicit `.env` in the current directory and (when different) the executable directory only for keys that are not already set. An explicit `--env-file` is loaded last and overrides all of those values. Missing implicit files and a missing explicitly named file are harmless, matching the Python reference; an existing file that cannot be read is a configuration error.

Highest precedence is therefore:

1. entries in the explicit `--env-file`;
2. inherited process environment values;
3. the current-directory `.env`;
4. the executable-directory `.env`.

This ordering is intentionally compatible with the Python reference. Keep local files out of source control and restrict their permissions, for example `chmod 600 .env`.

## CLI at a glance

Commands preserve the Python reference grammar and extend it for OpenProject v18 APIv3 parity (52 MCP tools and matching CLI commands). Resource identifiers accepted by the reference as strings (such as project, portfolio, and program identifiers) remain strings where applicable; other CLI resource IDs are numeric. All CLI leaf commands accept `--json`, `--env-file PATH`, `--help`, and `-h` unless noted. Form-backed work-package and time-entry writes additionally accept `--merge-json` and `--dry-run`.

```text
jinna health | whoami
jinna projects list [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna statuses list
jinna types list [--project PROJECT]
jinna users list [--project PROJECT] [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna queries list [--project PROJECT] [--page-size N] [--offset N]
jinna queries show ID
jinna queries default [--project PROJECT]
jinna priorities list
jinna categories list --project PROJECT
jinna versions list [--project PROJECT] [--filters JSON_ARRAY]
jinna time list [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna time show ID
jinna time form-create [--merge-json OBJECT]
jinna time form-update ID [--merge-json OBJECT]
jinna time create [--hours DURATION] [--spent-on DATE] [--project PROJECT] [--work-package ID] [--activity ID] [--comment TEXT]
jinna time update ID [--hours DURATION] [--spent-on DATE] [--project PROJECT] [--work-package ID] [--activity ID] [--comment TEXT]
jinna time delete ID
jinna time activities show ID
jinna time schema
jinna memberships list [--project PROJECT] [--page-size N] [--offset N]
jinna portfolios list [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna portfolios show ID
jinna programs list [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna programs show ID
jinna labels list [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna labels show ID
jinna custom-fields show ID
jinna custom-fields items ID [--parent ID] [--depth N] [--filters JSON_ARRAY]
jinna custom-fields item-show ID
jinna custom-options show ID
jinna revisions show ID
jinna wp list [--project PROJECT] [--page-size N] [--offset N] [--filters JSON_ARRAY]
jinna wp show ID
jinna wp comment ID --comment TEXT [--notify true|false]
jinna wp activities ID [--page-size N] [--offset N]
jinna wp available-projects ID [--page-size N] [--offset N]
jinna wp relation-candidates ID [--page-size N] [--offset N]
jinna wp available-watchers ID [--page-size N] [--offset N]
jinna wp revisions ID [--page-size N] [--offset N]
jinna wp watchers list ID
jinna wp watchers add ID --user USER_ID
jinna wp watchers remove ID --user USER_ID
jinna wp relations list ID
jinna wp relations show ID
jinna wp relations add ID --to WORK_PACKAGE_ID --type RELATION_TYPE [--description TEXT] [--lag N]
jinna wp relations update ID [--type RELATION_TYPE] [--description TEXT] [--lag N]
jinna wp relations remove --relation RELATION_ID
jinna wp form-dump-create --project PROJECT [--merge-json OBJECT]
jinna wp form-update ID [--merge-json OBJECT]
jinna wp create --project PROJECT --type-id TYPE_ID --subject SUBJECT [--description MARKDOWN]
jinna wp update ID [--subject SUBJECT] [--description MARKDOWN] [--status-id STATUS_ID] [--status-href HREF]
jinna version
```

The exact Python-to-Go mapping, defaults, HTTP paths, and write flags are in [`docs/operations.md`](docs/operations.md). `jinna mcp [--env-file PATH]` is a separate local stdio server and is not a table command.

## Raw JSON and human output

- `--json` emits the complete object returned by the API, including `_type`, `_links`, `_embedded`, custom fields, unknown fields, and form validation data. It emits no table heading or decoration.
- Without `--json`, the CLI renders a concise summary/table suited to a terminal. Human output is presentation only and is not a replacement response schema.
- A successful empty response such as HTTP 204 is represented as `{}` in JSON mode.
- Malformed arguments are rejected before configuration and HTTP. `--filters` must be a JSON array; `--merge-json` must be a JSON object (or `@PATH` containing one).

Exit codes are stable enough for scripts: usage/configuration errors use `2`; API, validation, network, and output failures use `1`. Diagnostics are written to stderr. API errors preserve status, `message`, and `errorIdentifier` where available. API bodies and MCP error `details` are deterministically bounded to 4096 serialized bytes (nested data to depth 8 and strings to 1024 bytes); oversized optional data is truncated, while required error fields remain available. Authorization tokens are redacted before boundary output.

## Form-backed writes

OpenProject work-package and time-entry writes are hypermedia form workflows, not guessed `POST /work_packages`, `PATCH /work_packages/{id}`, `POST /time_entries`, or `PATCH /time_entries/{id}` shortcuts.

- **Create** (`wp create`, `time create`) bootstraps `projects/{project}/work_packages/form` or `time_entries/form`, merges the server payload with CLI flags/links and the `--merge-json` overlay, validates with the same form endpoint, and follows the returned `_links.commit.href` for the final POST.
- **Update** (`wp update`, `time update`) validates requested fields and links against `work_packages/{id}/form` (requiring the current `lockVersion` for work packages; time entries have no `lockVersion` in APIv3) and follows the returned `_links.commit.href` for the final PATCH.
- `--dry-run` returns the validated form and does not call its commit link. It is supported only as a meaningful safeguard for form-backed writes; `wp form-dump-create`, `wp form-update`, `time form-create`, and `time form-update` never commit in any case.
- `--merge-json` wins over flags/defaults. Nested `_links` values merge by relation, so an overlay can add or replace one relation without discarding the others.
- Validation errors, missing form payloads, missing `lockVersion` (for work packages), and missing commit links are visible errors. The client never guesses a commit path and never retries a write.

Use `--dry-run --json` first when introducing a new custom field or instance-specific relation. See [`docs/operations.md`](docs/operations.md) for payload examples and the complete safety behavior.

## Local MCP

Run the direct APIv3 MCP server with:

```bash
jinna mcp
# or: jinna mcp --env-file ./openproject.env
```

The process uses newline-delimited JSON-RPC over stdio. Protocol messages are written only to stdout; diagnostics go to stderr. It exposes 52 named tools (37 read, 15 write/form) for OpenProject v18 APIv3 parity and does not expose arbitrary URL/method/body, shell, file, or token-inspection tools. See [`docs/mcp.md`](docs/mcp.md) for the full tool inventory and the OpenProject v18 `/mcp` APIv3 gap table.

The selected SDK is `github.com/modelcontextprotocol/go-sdk v1.4.1`, with the `2025-06-18` protocol version. The project baseline is Go 1.25+, pinned to Go 1.26.12 by `mise.toml` and CI. The SDK is distributed under its upstream Apache-2.0/MIT/CC-BY-4.0 licensing transition; see [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) and [`docs/mcp.md`](docs/mcp.md).

## Scope and non-goals

This provider intentionally does **not**:

- proxy, tunnel, or silently switch to OpenProject's official `/mcp` endpoint;
- retry or automatically replay any write after an error;
- auto-page beyond the requested `pageSize`/`offset` page;
- expose arbitrary HTTP, shell, filesystem, or credential-management operations;
- provide browser/session-cookie login or an OAuth authorization flow for the local binary (official MCP OAuth is documented separately);
- port the Python virtual-environment/bootstrap helper;
- add attachments, wiki pages, budgets, calendars, or other endpoints absent from the reference inventory;
- publish Homebrew, Scoop, apt, or container packages in the initial release.

The official endpoint can have a different, administrator-customized tool set and response format. Do not assume its names or output are identical to local `jinna mcp`.

## Rollback

The release is additive and introduces no OpenProject schema migration. To roll back the client, stop using the current binary/integration and select the previous verified archive or module version. Disable the affected CLI/MCP operation or revert the binary if an operation diverges from the Python reference; do not compensate by sending a different request or replaying a failed write through another MCP path.

A binary rollback does not undo a successful OpenProject mutation. Review the OpenProject activity/audit history and use the normal, explicitly authorized API or UI correction workflow when data repair is required. Detailed migration and rollback steps are in [`docs/migration.md`](docs/migration.md).

## Official documentation

- [OpenProject API introduction](https://www.openproject.org/docs/api/introduction/) — APIv3, HAL+JSON, authentication, and instance API docs.
- [OpenProject API collections](https://www.openproject.org/docs/api/collections/) — `pageSize`, `offset`, filters, and collection response shape.
- [OpenProject MCP server](https://www.openproject.org/docs/system-admin-guide/integrations/mcp-server/) — remote `/mcp`, authentication, administration, and response customization.
- [OpenProject environment configuration](https://www.openproject.org/docs/installation-and-operations/configuration/environment/) — deployment configuration reference.

The linked OpenProject pages are versioned documentation for the current documentation site, not a guarantee that every OpenProject edition or release exposes every feature. Always check the running instance's `/api/docs`, `/api/v3/spec.json`, administrator settings, and release documentation before enabling an integration.
