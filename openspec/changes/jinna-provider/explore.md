# Exploration: Go `jinna-provider`

## Planning status

- **Requested depth:** Full OpenSpec planning package.
- **Signal depth:** Full. The change crosses a new Go module, an HTTP client with compatibility-sensitive behavior, a CLI, an MCP protocol boundary, release automation, and a distribution migration from Python.
- **Decided depth:** Full. The plan is now being applied in the isolated provider worktree; publication preparation and release evidence are tracked in `tasks.md` and `release-notes.md`.
- **Repository under change:** the standalone Go repository at `jinna-provider` (this repository).
- **Canonical remote/module:** `https://github.com/parada1104/jinna-provider` / `github.com/parada1104/jinna-provider`.
- **Reference repository:** `/Users/robert/proyectos/nnodes/jinna-client`, inspected read-only. It was not modified.

## Repository baseline

At planning time the provider repository contained only project instructions, OpenSpec configuration, and bootstrap metadata. The implementation now includes a Go module, source/tests, pinned quality and release workflows, and deterministic packaging scripts. `go test ./...` is runnable; current test/build evidence and release readiness are recorded in `release-notes.md`.

The Python reference is a self-contained Python 3.10+ package named `jinna-client`. Its runtime dependency is `httpx`; its console entry point is `jinna-pm`, with `python -m openproject_pm_client` and `run-jinna.py` as additional launch paths. The reference uses raw `dict[str, Any]` responses so that OpenProject HAL+JSON fields and instance-specific links remain available to callers. The Go provider is the published replacement; users of its release binary do not need this Python package.

## Findings from the Python reference

### Runtime and configuration

- `openproject_pm_client/config.py` loads a minimal `.env` file without an extra dependency.
- `OPENPROJECT_BASE_URL` is the instance origin and may optionally already end in `/api/v3`.
- `OPENPROJECT_API_TOKEN` is required.
- `OPENPROJECT_AUTH` defaults to `basic`; accepted values are `basic` and `bearer`.
- Basic auth encodes `apikey:<token>`; bearer auth sends `Authorization: Bearer <token>`.
- The Python CLI loads `.env` from the current directory, then from the package directory, then applies an explicit `--env-file` with override semantics.
- The client sends `Accept: application/hal+json, application/json`, a user-agent, follows redirects, and defaults to a 60-second timeout.

### HTTP and representation behavior

- `OpenProjectClient.resolve_href` preserves absolute HTTP(S) links and resolves relative links against the web origin, not by blindly concatenating the API root.
- `request_json` accepts a method, URL/path, JSON body, and query parameters; it sends `Content-Type: application/json` when a body is present.
- Successful empty responses (for example HTTP 204) become an empty object.
- Successful non-object JSON is rejected as an API error; the baseline contract is object-shaped HAL+JSON.
- Non-2xx responses preserve the status code, parsed error body when available, `message`, and `errorIdentifier` in `OpenProjectAPIError`.
- Collections use OpenProject's `pageSize`, `offset`, and JSON-encoded `filters` query parameters. The reference returns one requested page; it does not silently auto-page.
- Unknown response fields are retained. The port must not narrow HAL+JSON into lossy structs at the transport boundary.

### Endpoint-by-endpoint inventory and command mapping

The following is the compatibility baseline. Paths are relative to `/api/v3`; dynamic commit URLs come from a form response's `_links.commit.href` and must be resolved as HAL links.

| Python method | HTTP request | Python CLI command | Porting requirement |
|---|---|---|---|
| `get_me` | `GET /users/me` | `health`, `whoami` | Return raw user object; table output is CLI-only. |
| `list_projects` | `GET /projects?pageSize&offset` | `projects list` | Preserve defaults `100`, `1`. |
| `list_statuses` | `GET /statuses` | `statuses list` | Collection response remains raw. |
| `list_types_for_project` | `GET /projects/{project}/types` | `types list --project` | Accept numeric id or identifier as string. |
| `list_available_assignees_for_workspace` | `GET /workspaces/{id}/available_assignees` | internal to `users list` | Expose direct client method for parity. |
| `list_available_assignees_for_project` | `GET /projects/{id}/available_assignees` | internal to `users list` | Expose direct client method for parity. |
| `list_available_assignees` | workspace request, then project request only on HTTP 404 | `users list --project` | Do not fallback for auth, permission, network, or other statuses. |
| `list_work_packages` | `GET /projects/{project}/work_packages?pageSize&offset&filters` | `wp list --project` | `filters` is a JSON array encoded as one query value. |
| `get_work_package` | `GET /work_packages/{id}` | `wp show {id}` | Preserve `lockVersion` and `_links`. |
| `list_queries` | `GET /queries` or `GET /projects/{project}/queries?pageSize&offset` | `queries list [--project]` | Select path based only on project option. |
| `get_query` | `GET /queries/{id}` | `queries show {id}` | Return raw query. |
| `get_default_query` | `GET /queries/default` or project-scoped equivalent | `queries default [--project]` | Preserve both path forms. |
| `list_priorities` | `GET /priorities` | `priorities list` | Return raw collection. |
| `list_categories_for_project` | `GET /projects/{project}/categories` | `categories list --project` | Return raw collection. |
| `list_versions_for_project` | `GET /projects/{project}/versions` | `versions list --project` | Return raw collection. |
| `list_work_package_activities` | `GET /work_packages/{id}/activities?pageSize&offset` | `wp activities {id}` | Preserve defaults `30`, `1`. |
| `list_work_package_available_projects` | `GET /work_packages/{id}/available_projects?pageSize&offset` | `wp available-projects {id}` | Preserve defaults `50`, `1`. |
| `list_work_package_available_relation_candidates` | `GET /work_packages/{id}/available_relation_candidates?pageSize&offset` | `wp relation-candidates {id}` | Preserve defaults `50`, `1`. |
| `list_work_package_available_watchers` | `GET /work_packages/{id}/available_watchers?pageSize&offset` | `wp available-watchers {id}` | Preserve defaults `50`, `1`. |
| `list_work_package_revisions` | `GET /work_packages/{id}/revisions?pageSize&offset` | `wp revisions {id}` | Preserve defaults `30`, `1`. |
| `get_revision` | `GET /revisions/{id}` | `revisions show {id}` | Preserve revision fields and API errors. |
| `list_work_package_watchers` | `GET /work_packages/{id}/watchers` | `wp watchers list {id}` | Collection with no pagination arguments in baseline. |
| `add_work_package_watcher` | `POST /work_packages/{id}/watchers/{user}` | `wp watchers add {id} --user` | Empty or object success must be accepted. |
| `remove_work_package_watcher` | `DELETE /work_packages/{id}/watchers/{user}` | `wp watchers remove {id} --user` | HTTP 204 maps to `{}`. |
| `list_work_package_relations` | `GET /work_packages/{id}/relations` | `wp relations list {id}` | Preserve relation links. Go client uses `GET /relations?filters=[{"involved":{"operator":"=","values":["{id}"]}}]` since OpenProject v18 (see `openproject-v18-compat`). |
| `add_work_package_relation` | `POST /work_packages/{id}/relations` with `type` and `_links.to.href` | `wp relations add {id} --to --type` | Link format is `/api/v3/work_packages/{to}`. |
| `remove_relation` | `DELETE /relations/{id}` | `wp relations remove --relation` | HTTP 204 maps to `{}`. |
| `list_time_entries` | `GET /time_entries?pageSize&offset&filters` | `time list` | Preserve JSON filter encoding. |
| `get_time_entry` | `GET /time_entries/{id}` | `time show {id}` | Return raw time entry. |
| `list_memberships` | `GET /memberships?pageSize&offset&filters` | `memberships list [--project]` | Project filter is `[{"project": {"operator": "=", "values": [str(project)]}}]`; preserve exact JSON encoding. |
| `get_create_work_package_form` | `POST /projects/{project}/work_packages/form` | `wp form-dump-create --project` | Send optional object body; never commit. |
| `create_work_package` | `POST .../form` (bootstrap), `POST .../form` (validate), then dynamic commit `POST` | `wp create` | Merge server payload, flags, and JSON overlay; `--dry-run` stops after validation. |
| `update_work_package` | `GET /work_packages/{id}`, `POST /work_packages/{id}/form`, then dynamic commit `PATCH` | `wp update` | Require `lockVersion`; `--dry-run` stops after validation. |

### CLI surface inventory

The parser defines these leaf commands and options. The Go CLI must preserve command spelling and JSON behavior for the first compatible release; any intentional rename needs a migration note and an alias.

- Global-on-leaf options: `--json`, `--env-file PATH`.
- `health`, `whoami`.
- `projects list --page-size --offset`.
- `statuses list`.
- `types list --project`.
- `users list --project`.
- `queries list [--project] --page-size --offset`; `queries show ID`; `queries default [--project]`.
- `priorities list`.
- `categories list --project`; `versions list --project`.
- `time list --page-size --offset --filters`; `time show ID`.
- `memberships list [--project] --page-size --offset`.
- `revisions show ID`.
- `wp list --project --page-size --offset --filters`; `wp show ID`; `wp activities ID --page-size --offset`; `wp available-projects ID --page-size --offset`; `wp relation-candidates ID --page-size --offset`; `wp available-watchers ID --page-size --offset`; `wp revisions ID --page-size --offset`.
- `wp watchers list ID`; `wp watchers add ID --user`; `wp watchers remove ID --user`.
- `wp relations list ID`; `wp relations add ID --to --type`; `wp relations remove --relation`.
- `wp form-dump-create --project [--merge-json] [--dry-run]`; `wp create --project --type-id --subject [--description] [--merge-json] [--dry-run]`; `wp update ID [--subject] [--description] [--status-id] [--status-href] [--merge-json] [--dry-run]`.

Human-readable output is a presentation layer over the same raw response. `--json` must print the complete response, including unknown HAL fields, and errors must go to stderr with a non-zero exit status.

### Test inventory and Go mapping

The Python suite contains 13 client-flow tests in `tests/test_client_flows.py` and 3 test functions (5 parameterized cases/effective checks) in `tests/test_venv_utils.py`. The following names are the compatibility and red-green test plan for the later implementation:

| Python test | Go test/fixture target | Coverage |
|---|---|---|
| `test_resolve_href` | `TestResolveHref` | Absolute and relative HAL links resolve against origin. |
| `test_create_work_package_form_commit_flow` | `TestCreateWorkPackageFormCommitFlow` | Bootstrap form, validation form, dynamic POST commit. |
| `test_update_work_package_patch_flow` | `TestUpdateWorkPackagePatchFlow` | GET lock version, form validation, dynamic PATCH commit. |
| `test_list_available_assignees_for_project` | `TestListAvailableAssigneesForProject` | Project assignee collection. |
| `test_api_error_message` | `TestAPIErrorMessage` | 401 status, message, and error identifier. |
| `test_create_work_package_merge_json_overrides_and_links` | `TestCreateMergeOverlayAndLinks` | JSON overlay wins; `_links` merges by relation. |
| `test_update_work_package_dry_run_returns_form` | `TestUpdateDryRunSkipsCommit` | Form response returned; PATCH not sent. |
| `test_available_assignees_workspace_then_project_fallback` | `TestAssigneeWorkspace404ProjectFallback` | Fallback only on 404 and in fixed order. |
| `test_queries_and_lookup_endpoints` | `TestQueriesAndLookupEndpoints` | Queries, defaults, priorities, categories, versions. |
| `test_work_package_collaboration_endpoints` | `TestWorkPackageCollaborationEndpoints` | Activities, watchers, relations, 204 handling. |
| `test_time_memberships_render_endpoints` | `TestTimeEntriesAndMembershipsEndpoints` | Time entries and membership filters; the markdown renderer was retired for OpenProject v18. |
| `test_work_package_availability_and_revisions_endpoints` | `TestAvailabilityAndRevisionEndpoints` | Availability collections, pagination, revision detail. |
| `test_revision_not_found_raises_api_error` | `TestRevisionNotFoundAPIError` | 404 error propagation. |
| `test_package_name_from_requirement` | No port; `TestBinaryStartsWithoutPython` | Python dependency parsing is obsolete for a Go binary; replace with distribution smoke test. |
| `test_running_in_venv_false_for_system_python` | No port; `TestBinaryStartsWithoutPython` | No venv bootstrap in the Go design. |
| `test_running_in_venv_true_when_prefix_matches_venv` | No port; release/CLI smoke test | No symlink-sensitive Python launcher remains. |

There are no Python CLI parser tests. The Go plan therefore adds parser contract tests, JSON output tests, and MCP protocol tests instead of assuming the Python implementation proved them.

## OpenProject API and official MCP findings

The OpenProject API documentation describes APIv3 as a stable OpenAPI 3.1 hypermedia REST API using HAL+JSON, with `/api/v3/spec.json` and `/api/docs` available on an instance. It supports API tokens as bearer tokens or Basic auth (`apikey` plus token), matching the reference configuration.

OpenProject also documents an official MCP endpoint at `/mcp`. Its authentication follows regular OpenProject authentication; personal API-token use is intended for a locally run single-user MCP client, while shared OAuth uses a token with the `mcp` scope. Administrators can enable/disable the server, customize response format, and disable or rename individual tools/resources. These facts matter to integration selection but do not replace the direct API client: the official server can be unavailable, disabled, restricted by edition/instance policy, or offer a different tool set/version than this endpoint-complete port.

**Decision for planning:** `jinna-provider` owns a direct API client and a local stdio MCP server. It does not proxy `/mcp`, silently switch protocols, or claim that the official endpoint and local tool surface are identical. An integration guide will prefer the official endpoint when the user's instance exposes it and the desired MCP client can authenticate, and will document the local `jinna mcp` server as the deterministic fallback for local CLI/agent use and instances without a usable official MCP endpoint.

## Constraints and risks discovered

1. The provider has no module or runnable tests. Later implementation must bootstrap `go.mod` before `go test ./...` can provide evidence.
2. OpenProject is hypermedia and instance-specific. Struct-only modeling or hard-coded commit paths would lose compatibility; raw JSON plus typed request helpers is safer.
3. Form validation is a two-step protocol for create and a fetch/form/commit protocol for update. Skipping the form is not equivalent.
4. OpenProject naming says “work package”; project users may say card or ticket. The provider uses `wp` in the CLI for compatibility and documents aliases rather than silently changing endpoint semantics.
5. The official MCP server and direct API client have different lifecycle/authentication boundaries. Automatic runtime fallback could duplicate writes or hide permission errors; selection must be explicit/documented.
6. Credentials must never be logged, included in JSON output, or stored in repository artifacts. `.env` is local input only.

## Investigation-to-artifact trace

- This exploration supplies the evidence inventory and porting baseline.
- `proposal.md` turns the baseline into a scoped Full change with MVP and non-goals.
- `design.md` specifies package boundaries, protocol seams, compatibility decisions, official-MCP fallback, ownership, naming, and release targets.
- `specs/jinna-provider/spec.md` turns the decisions into RFC 2119 requirements and Given/When/Then scenarios.
- `tasks.md` sequences implementation-ready work and test evidence for a later worker.
