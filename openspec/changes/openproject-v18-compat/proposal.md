# Proposal: OpenProject v18 compatibility

## Why

OpenProject v18 changed two APIv3 endpoints that `jinna` used. Robert checked both against production before and after the upgrade:

1. `GET /api/v3/work_packages/{id}/relations` is deprecated and answers with a `308` redirect to `/api/v3/relations` filtered by `involved`.
2. The markdown render endpoint (`POST` under `/api/v3/render/`) was removed and answers `410 Gone`.

## Scope

- `wp relations list ID` (CLI), `work_package_relations_list` (MCP) and `Client.ListWorkPackageRelations` call `GET /api/v3/relations?filters=[{"involved":{"operator":"=","values":["<id>"]}}]`. The output is still the raw relation collection for relations that involve the work package.
- The markdown render surface is retired on purpose: the `jinna render markdown` CLI command, the client method and the MCP tool are removed, together with their tests, docs, spec rows and compatibility-matrix row. Calling the command now fails with `usage error: unknown command "render"` (exit 2). The MCP server no longer lists the tool.

## Non-goals

- `wp relations add` (`POST /work_packages/{id}/relations`) and `wp relations remove` (`DELETE /relations/{id}`) do not change. Both are still documented and routed in v18.
- No pagination is added to `relations list`. It sends the same query as v18's own redirect, so the page size is the server default, as it was after the redirect.
- No `ai-specs-cli` recipe `min_version` bump. That needs a new jinna release and a separate authorization.

## Evidence (APIv3, OpenProject v18.0.0)

- `lib/api/v3/work_packages/work_package_relations_api.rb@v18.0.0`: `get` builds `filters = [{ involved: { operator: "=", values: [@work_package.id.to_s] } }]`, redirects to `path_for(:relations, filters:)` and returns `status 308`. `post` (create) is still mounted.
- `docs/api/apiv3/paths/relations.yml`: "`involved` - ID of either the `from` or the `to` work package". Generic filter grammar (`docs/api/filters`): values are an array of strings.
- `docs/api/apiv3/paths/relation.yml`: `DELETE` returns `204`. `docs/api/apiv3/paths/work_package_relations.yml`: `POST` returns `201`.
- `lib/api/v3/render/render_api.rb@v18.0.0`: every render format `post` returns `status :gone` (upstream commit "Remove Render API endpoints", 7bbf50a).

## Risks and rollback

- Breaking change for consumers of the removed render command and tool. The removal is intentional, because the endpoint no longer works on v18.
- `relations list` returns one server-default page, so a work package with more relations than that page holds is truncated. This is the same behavior the v18 redirect already had.
- Rollback: revert this change. The old relations route still answers through the 308 redirect.
