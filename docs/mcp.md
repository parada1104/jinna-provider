# MCP integration and fallback policy

OpenProject MCP has two different deployment boundaries. The **official** server is a remote, instance-owned endpoint at `https://<instance>/mcp`. The **local** `jinna mcp` command is a provider-owned stdio process that calls the instance's `/api/v3` endpoints directly. They are complementary choices, not two transports that `jinna` automatically switches between.

## Choose an integration explicitly

Use this decision order for an MCP-capable host:

1. **Prefer the official endpoint** when the running OpenProject deployment exposes `/mcp`, the selected host supports its remote transport, its authentication flow is acceptable, and the required tools are enabled by the administrator.
2. **Choose local `jinna mcp`** when `/mcp` is absent, disabled, inaccessible to the selected host, restricted by deployment policy, or does not provide an operation required by the integration.
3. **Choose the `jinna` CLI/direct API** for terminal, script, CI, or other deterministic requests that do not need MCP.
4. **Never auto-proxy or silently replay writes.** If an official MCP request fails, a human or calling integration must explicitly choose whether to retry through the official endpoint, use local direct API, or stop. `jinna` never probes `/mcp` and then repeats a failed write through `/api/v3`.

The official server and local tools can have different names, descriptions, response formats, versions, permissions, and enabled operations. A successful health check on one path does not authorize or imply a request on the other path.

## Official OpenProject MCP

Configure the remote URL supplied by the instance administrator:

```text
https://openproject.example.test/mcp
```

The official endpoint uses the authentication mechanisms supported by regular OpenProject API endpoints:

- **Personal API token** is intended for a local, single-user MCP client. Follow the selected MCP host's secret configuration; do not put the token in a checked-in host configuration.
- **OAuth** is intended for a shared/web application serving multiple users. An OpenProject administrator creates an OAuth application and grants the `mcp` scope; the application must follow the host's redirect and confidentiality requirements.

OpenProject administrators can configure MCP under **Administration → Artificial Intelligence (AI) → Model Context Protocol (MCP)**. The current documentation describes controls to enable or disable the server, customize titles/descriptions, choose response format (`Full`, `Structured content only`, or `Content only`), and disable or rename individual tools/resources. Therefore an official tool name or response shape is not a stable synonym for a local `jinna` tool.

Read the official guidance before enabling it:

- [OpenProject MCP server](https://www.openproject.org/docs/system-admin-guide/integrations/mcp-server/) — endpoint, authentication, administration, and customization.
- [OpenProject API introduction](https://www.openproject.org/docs/api/introduction/) — API authentication and the HAL+JSON/APIv3 model.
- [OpenProject environment configuration](https://www.openproject.org/docs/installation-and-operations/configuration/environment/) — deployment settings reference.

### Version and edition assumptions

The links above are the current OpenProject documentation site, not a promise that every OpenProject version, edition, hosting plan, or administrator policy includes the official MCP feature. Treat `/mcp` as an instance capability to verify. Before selecting it, check the running instance's release documentation and administrator settings, request `https://<instance>/api/docs` if available, and confirm the actual tools/auth policy exposed to the host. If `/mcp` returns not found, is disabled, is blocked by policy, or lacks a needed operation, use the explicit local fallback below.

## Local `jinna mcp`

Start the local server as a child process of an MCP host:

```bash
jinna mcp
jinna mcp --env-file ./openproject.env
```

The server:

- reads `OPENPROJECT_BASE_URL`, `OPENPROJECT_API_TOKEN`, and optional `OPENPROJECT_AUTH` (`basic` by default or `bearer`);
- sends requests directly to OpenProject APIv3, never to `/mcp`;
- uses newline-delimited JSON-RPC over stdin/stdout;
- writes protocol messages only to stdout and diagnostics only to stderr;
- returns raw HAL+JSON objects, including unknown fields and form validation data;
- validates named tool arguments and has no arbitrary URL, HTTP method/body, shell, file, or token-inspection tool;
- requires explicit write-tool calls and never retries or auto-confirms them.

Example host configuration (use the host's documented config location and secret mechanism; `<token>` is a placeholder, not a value to commit):

```json
{
  "mcpServers": {
    "jinna": {
      "command": "/path/to/jinna",
      "args": ["mcp"],
      "env": {
        "OPENPROJECT_BASE_URL": "https://openproject.example.test",
        "OPENPROJECT_API_TOKEN": "<token>",
        "OPENPROJECT_AUTH": "basic"
      }
    }
  }
}
```

For a local env file instead of host-managed variables:

```json
{
  "mcpServers": {
    "jinna": {
      "command": "/path/to/jinna",
      "args": ["mcp", "--env-file", "/secure/path/openproject.env"]
    }
  }
}
```

Protect the env file (`chmod 600`) and use the host's secret store where possible. Do not pass the token as an MCP argument, place it in a tool payload, or echo it into diagnostics.

## Local protocol/version facts

The selected dependency is:

- SDK: [`github.com/modelcontextprotocol/go-sdk v1.4.1`](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk/mcp@v1.4.1)
- MCP protocol: `2025-06-18`, supported by v1.4.1; see the [`v1.4.1 protocol source`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/shared.go).
- SDK license: the upstream Apache-2.0/MIT/CC-BY-4.0 licensing transition; see [`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md).
- Go baseline: `1.25+`; release builds pin Go `1.25.14` through `mise.toml` and GitHub Actions.

The v1.4.1 upgrade resolves the reachable SDK advisories reported for v1.3.1. This section describes the selected local implementation, not a claim that an official OpenProject server uses the same SDK or protocol release. The provider distribution includes the applicable upstream licensing notice in `THIRD_PARTY_NOTICES.md`.

## Local tool inventory

The local registry exposes one named tool per supported client operation. Read tools are annotated read-only; write tools require an explicit call. Identifiers accept strings or integers where OpenProject accepts either.

### Read tools

```text
health
projects_list
statuses_list
types_list
users_list
queries_list
query_get
query_default
priorities_list
categories_list
versions_list
work_packages_list
work_package_get
work_package_activities
work_package_available_projects
work_package_relation_candidates
work_package_available_watchers
work_package_revisions
revision_get
work_package_watchers_list
work_package_relations_list
time_entries_list
time_entry_get
memberships_list
render_markdown
```

Common input names are `project_id`, `work_package_id`, `query_id`, `revision_id`, and `time_entry_id`. Collection tools accept optional `page_size` and `offset`, and list tools that support API filters accept a JSON `filters` array. `memberships_list` accepts an optional `project_id` and generates the OpenProject project equality filter.

### Write and form tools

```text
work_package_form_create
work_package_create
work_package_update
work_package_watchers_add
work_package_watchers_remove
work_package_relations_add
work_package_relations_remove
```

Write inputs are intentionally narrow:

| Tool | Required/important inputs | Effect |
|---|---|---|
| `work_package_form_create` | `project_id`, optional `merge_json` object | Validate/inspect a create form; never commits |
| `work_package_create` | `project_id`, `type_id`, `subject`; optional `description`, `merge_json`, `dry_run` | Form bootstrap → validation → dynamic POST commit, unless dry-run |
| `work_package_update` | `work_package_id` and at least one update field | GET lock version → validation form → dynamic PATCH commit, unless dry-run |
| `work_package_watchers_add` | `work_package_id`, `user_id` | Add watcher |
| `work_package_watchers_remove` | `work_package_id`, `user_id` | Remove watcher |
| `work_package_relations_add` | `work_package_id`, `to_work_package_id`, `relation_type` | Add relation |
| `work_package_relations_remove` | `relation_id` | Remove relation |

`merge_json` must be an object, not a URL or arbitrary request envelope. It overlays flags/defaults; nested `_links` values merge by relation. `dry_run: true` returns the validated form and makes no commit/PATCH request. Validation errors and missing dynamic payload/commit links are returned as structured tool errors whose `details` object is deterministically capped at 4096 serialized bytes, with nested data limited to depth 8 and strings to 1024 bytes. Status, `message`, and `errorIdentifier` are prioritized when optional details are omitted, and credentials remain redacted. The local MCP server does not expose a generic `request(method, url, body)` tool.

## Response and error boundary

Official MCP response format is controlled by the OpenProject administrator. Local `jinna mcp` returns raw HAL+JSON from APIv3 as structured tool data and preserves `_type`, `_links`, `_embedded`, custom fields, unknown fields, and form validation metadata. HTTP 204 success is represented as an empty object.

Local failures identify API, validation, transport, or argument errors without returning authorization headers or API-token values. API errors retain status, `message`, and `errorIdentifier` where available. API bodies and MCP `details` are deterministically bounded to 4096 serialized bytes, nested data to depth 8, and strings to 1024 bytes; optional oversized data is marked/truncated while required identity fields remain available. A network, permission, or validation failure is not evidence that the other MCP path should be attempted automatically.

## Selection examples

| Situation | Explicit choice |
|---|---|
| Deployment exposes `/mcp`; host supports its remote transport and required tools | Configure official OpenProject MCP |
| Administrator disabled `/mcp` or disabled/renamed a needed tool | Use local `jinna mcp` or CLI direct API |
| Host cannot reach the remote endpoint but can run local processes | Use local `jinna mcp` |
| Official OAuth policy is unacceptable for this host | Use an approved personal-token local setup or CLI, subject to policy |
| Terminal/CI needs a stable script interface | Use `jinna ... --json` |
| Official MCP write returns an error | Stop or explicitly choose a reviewed retry path; never let `jinna` replay it |

The fallback is deterministic because the operator selects it, not because the provider guesses whether an official request succeeded.
