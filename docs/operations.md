# Operator guide

This guide covers installing `jinna`, configuring an OpenProject APIv3 connection, migrating command usage from `jinna-pm`, and operating read and form-backed write commands safely.

## Install and verify

### Release archive

The initial release matrix is:

| OS | Architectures |
|---|---|
| Linux | `amd64`, `arm64` |
| macOS | `amd64`, `arm64` |
| Windows | `amd64` |

Use the archive and checksum manifest supplied by the repository's release process. Verify the archive before extracting it; on a Unix-like host, for example:

```bash
sha256sum -c SHA256SUMS
```

The archive contains the versioned `jinna` binary, license, and operator documentation. Do not run an archive from an untrusted mirror, and do not put an API token in an archive, command-line argument, or repository artifact.

### Go install or source build

The canonical public module is `github.com/parada1104/jinna-provider`:

```bash
go install github.com/parada1104/jinna-provider/cmd/jinna@v0.1.0
```

Tagged source and release archives are published at [github.com/parada1104/jinna-provider/releases](https://github.com/parada1104/jinna-provider/releases).

Use the tag approved and published by your repository administrator. For a source build:

```bash
go build -o ./bin/jinna ./cmd/jinna
./bin/jinna version
```

`jinna version` reports the release version and, when supplied by a release build, the commit and UTC build date. It does not report credentials or local absolute paths. The maintainer build baseline is Go 1.25 or newer (the repository pins Go 1.26.11 with Mise and CI); release artifacts do not require Go, Mise, or a Python runtime.

## Configure a connection

`jinna` uses API-token authentication against OpenProject APIv3. Set these values in the environment or in a local dotenv file:

| Setting | Required | Accepted value/format |
|---|---:|---|
| `OPENPROJECT_BASE_URL` | Yes | Absolute `http://` or `https://` origin, optionally ending in `/api/v3`; no URL credentials, query, or fragment. |
| `OPENPROJECT_API_TOKEN` | Yes | OpenProject API token. It is never printed by the provider. |
| `OPENPROJECT_AUTH` | No | `basic` (default) or `bearer`, case-insensitive. |

Example with inherited environment variables (the token below is only a placeholder):

```bash
export OPENPROJECT_BASE_URL="https://openproject.example.test"
export OPENPROJECT_API_TOKEN="<token>"
# Optional:
export OPENPROJECT_AUTH=basic
jinna health --json
```

A URL supplied as `https://openproject.example.test/api/v3` is normalized to the same API root as the origin-only form. The client sends requests below `/api/v3`, while relative HAL links are resolved against the web origin. Do not append `/api/v3` to an already normalized command URL or try to construct dynamic form commit URLs yourself.

### Dotenv loading and precedence

The loader starts with inherited process environment values. It then reads an implicit `.env` from the current working directory and, when different, the executable directory, filling only keys that are not already present. Finally, an explicit `--env-file PATH` is read and overrides all existing values from the process and implicit files.

Highest precedence is:

1. explicit `--env-file PATH`;
2. inherited process environment;
3. current-directory `.env`;
4. executable-directory `.env`.

Missing implicit files and a missing explicitly named file are ignored, matching the Python reference. An existing file that cannot be read is a configuration error. Supported dotenv syntax is intentionally small: `KEY=VALUE`, optional `export`, blank lines, comments, and simple single/double quotes. Keep local files outside version control:

```bash
chmod 600 .env openproject.env
jinna health --env-file ./openproject.env --json
```

`--env-file` is a leaf option, so place it after the command (and subcommands where present). The MCP command supports it directly: `jinna mcp --env-file ./openproject.env`.

## Authentication and token safety

With the default `OPENPROJECT_AUTH=basic`, the provider sends the equivalent of `Authorization: Basic <base64("apikey:<token>")>`. The username is literally `apikey`, not the OpenProject login. With `OPENPROJECT_AUTH=bearer`, it sends `Authorization: Bearer <token>`.

The client also sends `Accept: application/hal+json, application/json`, a versioned `jinna-provider` user agent, and `Content-Type: application/json` for requests with JSON bodies. HTTP redirects are followed for `GET`/`HEAD` requests only; mutating requests (`POST`, `PATCH`, `DELETE`) are never replayed across redirects. Requests have a 60-second default timeout, and there is no automatic retry, including for form commits, watcher/relation mutations, or other writes.

Never place a token in:

- command arguments, shell history, a checked-in `.env`, or a support bundle;
- `--merge-json`, filters, or an OpenProject resource body;
- logs, issue reports, screenshots, or JSON output;
- an MCP tool argument or an MCP server name/description.

If a token is suspected to be exposed, revoke it in OpenProject and create a replacement before continuing. A configuration or API error should identify the setting/status without disclosing the token; API diagnostics retain safe, bounded error details. Structured API bodies and MCP error `details` are deterministically capped at 4096 serialized bytes, nested data is limited to depth 8, and strings are limited to 1024 bytes. Status, `message`, and `errorIdentifier` are retained when available; oversized optional data is marked/truncated rather than emitted without a bound.

## Command reference and Python mapping

The following table maps the public Python `jinna-pm` command grammar to `jinna`. The right column is the direct APIv3 operation. A command returns one requested page; it does not silently follow a HAL `next` link.

| `jinna` command | Python reference / APIv3 role | APIv3 request/behavior |
|---|---|---|
| `health`, `whoami` | authenticated-user check | `GET /users/me` |
| `projects list` | list projects | `GET /projects?pageSize&offset&filters`; defaults `100`, `1` |
| `statuses list` | list statuses | `GET /statuses` |
| `types list [--project PROJECT]` | global or project types | Global `GET /types` or project `GET /projects/{project}/types` |
| `users list [--project PROJECT]` | global users or available assignees | Without `--project`: `GET /users?pageSize&offset&filters` (defaults `100`, `1`; requires `manage_user`). With `--project`: try `GET /workspaces/{id}/available_assignees`, retry project path only on HTTP 404 |
| `queries list [--project PROJECT]` | saved query collection | Global `GET /queries` or project `GET /projects/{project}/queries`; defaults `50`, `1` |
| `queries show ID` | saved query detail | `GET /queries/{id}` |
| `queries default [--project PROJECT]` | default saved query | Global `GET /queries/default` or project `/projects/{project}/queries/default` |
| `priorities list` | priorities | `GET /priorities` |
| `categories list --project PROJECT` | project categories | `GET /projects/{project}/categories` |
| `versions list [--project PROJECT]` | global or project versions | Global `GET /versions?filters` or project `GET /projects/{project}/versions` |
| `time list` | time entries | `GET /time_entries?pageSize&offset&filters`; defaults `50`, `1` |
| `time show ID` | time entry detail | `GET /time_entries/{id}` |
| `time form-create` | time-entry create form inspection | `POST /time_entries/form` with `{}` or `--merge-json`; never commits |
| `time form-update ID` | time-entry update form inspection | `POST /time_entries/{id}/form` with `{}` or `--merge-json`; never commits |
| `time create` | create time entry | Bootstrap `POST /time_entries/form`, validate form, dynamic commit `POST` |
| `time update ID` | update time entry | Validate `POST /time_entries/{id}/form` (no `lockVersion`), dynamic commit `PATCH` |
| `time delete ID` | delete time entry | `DELETE /time_entries/{id}`; 204 becomes `{}` |
| `time activities show ID` | time-entry activity detail | `GET /time_entries/activities/{id}` |
| `time schema` | time-entry schema | `GET /time_entries/schema` |
| `memberships list [--project PROJECT]` | memberships | `GET /memberships?pageSize&offset&filters`; defaults `100`, `1`; project filter is generated |
| `portfolios list` | list portfolios | `GET /portfolios?pageSize&offset&filters`; defaults `100`, `1` |
| `portfolios show ID` | portfolio detail | `GET /portfolios/{id}` |
| `programs list` | list programs | `GET /programs?pageSize&offset&filters`; defaults `100`, `1` |
| `programs show ID` | program detail | `GET /programs/{id}` |
| `labels list` | list labels | `GET /labels?pageSize&offset&filters`; defaults `100`, `1` |
| `labels show ID` | label detail | `GET /labels/{id}` |
| `custom-fields show ID` | custom field detail | `GET /custom_fields/{id}` |
| `custom-fields items ID` | hierarchical custom field items | `GET /custom_fields/{id}/items` with optional `parent`, `depth`, `filters` |
| `custom-fields item-show ID` | custom field item detail | `GET /custom_field_items/{id}` |
| `custom-options show ID` | custom option detail | `GET /custom_options/{id}` |
| `revisions show ID` | revision detail | `GET /revisions/{id}` |
| `wp list [--project PROJECT]` | global or project work packages | Global `GET /work_packages?pageSize&offset&filters` or project `GET /projects/{project}/work_packages?pageSize&offset&filters`; defaults `50`, `1` |
| `wp show ID` | work package detail | `GET /work_packages/{id}` |
| `wp comment ID --comment TEXT [--notify true\|false]` | post work-package comment | `POST /work_packages/{id}/activities` with `{"comment":{"raw":...}}` and optional `notify` query parameter |
| `wp activities ID` | activities | `GET /work_packages/{id}/activities?pageSize&offset`; defaults `30`, `1` |
| `wp available-projects ID` | available projects | `GET /work_packages/{id}/available_projects?pageSize&offset`; defaults `50`, `1` |
| `wp relation-candidates ID` | relation candidates | `GET /work_packages/{id}/available_relation_candidates?pageSize&offset`; defaults `50`, `1` |
| `wp available-watchers ID` | available watchers | `GET /work_packages/{id}/available_watchers?pageSize&offset`; defaults `50`, `1` |
| `wp revisions ID` | work package revisions | `GET /work_packages/{id}/revisions?pageSize&offset`; defaults `30`, `1` |
| `wp watchers list ID` | watcher collection | `GET /work_packages/{id}/watchers` |
| `wp watchers add ID --user USER_ID` | add watcher | `POST /work_packages/{id}/watchers/{user}` |
| `wp watchers remove ID --user USER_ID` | remove watcher | `DELETE /work_packages/{id}/watchers/{user}`; 204 becomes `{}` |
| `wp relations list ID` | relations involving the work package (as `from` or `to`) | `GET /relations?filters=[{"involved":{"operator":"=","values":["{id}"]}}]`; OpenProject v18 answers the old `GET /work_packages/{id}/relations` with a 308 to this query; page size is the server default |
| `wp relations show ID` | relation detail | `GET /relations/{id}` |
| `wp relations add ID --to WP_ID --type TYPE [--description TEXT] [--lag N]` | add relation | `POST /work_packages/{id}/relations` with relation `type`, `_links.to.href`, and optional `description`, `lag` |
| `wp relations update ID [--type TYPE] [--description TEXT] [--lag N]` | update relation | `PATCH /relations/{id}` with any of `type`, `description`, `lag` |
| `wp relations remove --relation RELATION_ID` | remove relation | `DELETE /relations/{id}`; 204 becomes `{}` |
| `wp form-dump-create --project PROJECT` | create-form inspection | `POST /projects/{project}/work_packages/form` with `{}` or `--merge-json`; never commits |
| `wp form-update ID` | update-form inspection | Auto-fetch `lockVersion` via `GET /work_packages/{id}` when omitted/null, then `POST /work_packages/{id}/form`; never commits |
| `wp create --project PROJECT --type-id TYPE_ID --subject SUBJECT` | create work package | Bootstrap form, validate form, dynamic commit `POST` |
| `wp update ID` | update work package | Get `lockVersion`, validate form, dynamic commit `PATCH` |

Use `jinna --help` or `jinna <group> --help` for a short usage line. The full set of common options is:

- `--json`: complete raw response instead of human output;
- `--env-file PATH`: explicit dotenv override;
- `--help`/`-h`: usage without an API request;
- `--page-size N`, `--offset N`: collection page controls where supported;
- `--filters JSON_ARRAY`: a JSON array for `projects list`, `users list` (global), `versions list` (global), `time list`, `wp list`, `portfolios list`, `programs list`, `labels list`, and `custom-fields items`;
- `--merge-json OBJECT_OR_@PATH`, `--dry-run`: form-backed work-package and time-entry commands.

## Filters and pagination

`--filters` is parsed before configuration and HTTP. It must be a JSON array, and the complete array is encoded as one OpenProject `filters` query value. For example:

```bash
jinna wp list --project demo \
  --page-size 25 --offset 2 \
  --filters '[{"status_id":{"operator":"o","values":["1"]}}]' \
  --json
```

`memberships list --project PROJECT` does not take a free-form filters flag. It generates the OpenProject equality filter equivalent to:

```json
[{"project":{"operator":"=","values":["PROJECT"]}}]
```

No client-side second filtering pass is applied, and no endpoint is auto-paged. Request another page explicitly with `--offset`.

## Raw JSON versus human output

Use `--json` when another tool or agent needs the API response. The output is the complete raw object, preserving HAL links, embedded objects, custom fields, unknown fields, and form validation metadata. It is indented JSON with no table prefix.

Without `--json`, the CLI renders a concise table or summary. Examples of human output include authenticated user, collection rows, work-package subject/status, and a form validation count. Human output is a presentation layer and must not be parsed as an API schema.

A successful empty response, including a 204 watcher/relation delete, is represented as `{}` in JSON mode. Errors are written to stderr and never masquerade as successful stdout.

### Exit status

| Exit code | Meaning |
|---:|---|
| `0` | Command completed successfully |
| `1` | API, validation, network/transport, or output failure |
| `2` | Usage or configuration failure; no API request is made for malformed arguments |

API diagnostics retain status code, server `message`, `errorIdentifier`, and a safe bounded body when present. A non-JSON error body is summarized safely. Structured bodies and MCP error `details` are capped at 4096 serialized bytes, nested data is limited to depth 8, and strings are capped at 1024 bytes; status, `message`, and `errorIdentifier` are prioritized when optional data must be omitted. Token values and authorization headers are redacted.

## Form-backed create and update

OpenProject form workflows are instance-aware and may contain custom fields and dynamic action links. Do not replace them with guessed resource URLs.

### Inspect a create form

```bash
jinna wp form-dump-create --project demo --json
```

The command posts `{}` to the project's form endpoint and returns the raw form. `--merge-json` can supply an object body, including an `@PATH` form:

```bash
jinna wp form-dump-create --project demo \
  --merge-json '@form-input.json' --json
```

This command never follows a commit link. `--dry-run` is accepted for compatibility but is redundant because form-dump has no commit step.

### Create

```bash
jinna wp create --project demo --type-id 1 \
  --subject "Release checklist" \
  --description "**Owner:** platform" \
  --merge-json '@custom-fields.json' \
  --dry-run --json
```

The sequence is:

1. POST `{}` to `/projects/{project}/work_packages/form` to obtain the server payload.
2. Merge type/project links, subject, optional Markdown description, and the JSON overlay into that payload.
3. POST the merged payload to the same form endpoint for server validation.
4. With `--dry-run`, return that validated form and stop.
5. Without `--dry-run`, resolve `_links.commit.href` from the validated form and POST its embedded payload.

The final commit link is server-provided. A missing bootstrap payload, validation error, missing embedded payload, or missing commit link is an error; the client does not guess `/work_packages`.

### Update

```bash
jinna wp update 42 --subject "Updated subject" --dry-run --json
jinna wp update 42 --status-href '/api/v3/statuses/7' --json
```

The sequence is:

1. GET `/work_packages/{id}` and require `lockVersion`.
2. Build the requested fields and links, including the status option.
3. Apply `--merge-json` as the final overlay.
4. POST `/work_packages/{id}/form` for server validation.
5. With `--dry-run`, return the validated form and do not PATCH.
6. Without `--dry-run`, resolve `_links.commit.href` and PATCH its embedded payload.

`--status-href` is chosen over `--status-id` while building the initial update body. The JSON overlay is applied after flags and therefore wins when it supplies the same field or relation. A missing lock version, validation error, payload, or commit link stops the operation.

### Time entry create and update

Time entries use the same hypermedia form workflow as work packages, except that `TimeEntry` has no `lockVersion` in OpenProject APIv3:

```bash
jinna time form-create --json
jinna time create --hours PT1H30M --spent-on 2026-04-01 --work-package 42 --activity 1 --dry-run --json
jinna time update 12 --hours PT2H --comment "Updated entry" --json
```

- `time form-create` and `time form-update ID` post `{}` (or `--merge-json`) to `/time_entries/form` or `/time_entries/{id}/form` and never commit.
- `time create` bootstraps `POST /time_entries/form`, merges flags (`--hours`, `--spent-on`, `--project`, `--work-package`, `--activity`, `--comment`) and `--merge-json`, validates on the form endpoint, and follows `_links.commit.href` with `POST` unless `--dry-run` is set.
- `time update ID` posts requested fields and `--merge-json` to `POST /time_entries/{id}/form` and follows `_links.commit.href` with `PATCH` unless `--dry-run` is set.

### Overlay rules

`--merge-json` must decode to an object. Values from the overlay win over CLI flags and defaults. Nested `_links` objects merge by relation key, so this overlay adds `status` without dropping `type` or `project`:

```json
{
  "subject": "from-json",
  "_links": {
    "status": {"href": "/api/v3/statuses/7"}
  },
  "customField42": "instance value"
}
```

Use a local file for large or sensitive custom-field payloads, but never commit it. Invalid JSON or a scalar overlay is rejected before HTTP.

## Safe failure and rollback

A failed request is visible and typed as configuration, API, validation, or transport failure. The provider does not retry, fall back from an official MCP write, or silently replay a write using another path. On failure:

1. Save the stderr diagnostic without adding credentials to the report.
2. Check OpenProject activity/audit history before attempting any correction.
3. Repeat only after the operator determines that the request was not committed and explicitly chooses the same or a corrected path.
4. For a suspected client divergence, stop using that operation and pin the previous verified binary/version or use the Python reference while investigating.

Rollback is additive at the binary level: select the previous release archive/module version or disable the affected operation. No OpenProject schema migration is introduced. A binary rollback cannot undo an already successful mutation; repair data only through a separately authorized OpenProject UI/API workflow.

## Version and deployment assumptions

The provider consumes OpenProject APIv3 and preserves raw HAL+JSON at its boundary. The instance's own `/api/docs` and `/api/v3/spec.json` are the source of truth for enabled endpoints, custom fields, and form links. The public API guide is at [OpenProject API introduction](https://www.openproject.org/docs/api/introduction/), and collection behavior is described in [API collections](https://www.openproject.org/docs/api/collections/).

This guide does not claim that every OpenProject release, edition, hosting plan, or administrator policy exposes the same endpoint set. Confirm the running instance before enabling writes; an endpoint or form link can be unavailable because of version, edition, permissions, or configuration.
