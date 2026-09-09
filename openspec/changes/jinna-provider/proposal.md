# Proposal: `jinna-provider` Go client, CLI, and MCP bridge

## Summary

Create a standalone Go implementation of the existing Jinna/OpenProject APIv3 client. The first release is a mechanical, endpoint-by-endpoint port of the Python reference at `/Users/robert/proyectos/nnodes/jinna-client`, with compatibility-preserving HTTP/auth/pagination/form/error behavior, a scripting-friendly CLI, and a local stdio MCP server that both use the same core client.

The result is a single `jinna` binary that can run on supported developer and agent environments without Python, a virtual environment, or a package bootstrap step. Direct APIv3 access remains the implementation baseline and deterministic fallback when OpenProject's official `/mcp` endpoint is unavailable, disabled, unsupported by the selected MCP host, or does not expose the required operation.

## Why this change

The Python client is useful but requires Python packaging and virtual-environment setup, and it does not provide a first-party MCP boundary. A Go binary simplifies distribution and gives terminal agents, CI jobs, and MCP-capable hosts one versioned executable. The migration must not trade away OpenProject's hypermedia behavior: HAL links, instance-specific form payloads, validation errors, dynamic commit links, and unknown fields are part of the API contract.

## Goals

1. Port every public API operation currently represented by `OpenProjectClient` before adding new product behavior.
2. Preserve request methods, APIv3 paths, query parameter names/defaults, auth modes, headers, redirects, timeout, response shape, 204 handling, error details, and dynamic HAL link resolution.
3. Preserve the Python CLI's command names and flags where practical, including raw `--json`, `.env` loading, `--merge-json`, and `--dry-run` semantics.
4. Expose a bounded local MCP server that invokes named client operations, returns raw HAL+JSON, and never becomes an arbitrary URL proxy or shell executor.
5. Document the official OpenProject MCP server as the preferred external integration when available and the direct `jinna` client/MCP server as the fallback; do not silently proxy or auto-switch a write operation.
6. Ship reproducible release artifacts for the agreed Go targets as one binary per target, with checksums and version metadata.
7. Leave the Python repository and this provider's production tree untouched until a later implementation authorization; this change creates planning artifacts only.

## Non-goals / MVP exclusions

- No redesign of the OpenProject API or invention of a second resource model.
- No automatic pagination beyond the requested `pageSize`/`offset` page.
- No arbitrary HTTP request command, arbitrary MCP URL tool, shell tool, or credential-management service.
- No proxying, tunneling, or protocol translation to OpenProject's official `/mcp` endpoint.
- No attempt to make the local MCP tool names or response format identical to an official server whose administrators may customize them.
- No browser/session-cookie authentication, OAuth authorization-server flow, or interactive token issuance in the first release; retain API-token Basic and Bearer modes, and document official MCP OAuth separately.
- No attachments, wiki pages, budgets, calendars, or additional APIv3 endpoints absent from the reference inventory.
- No venv/bootstrap helper equivalent; replacing Python launcher behavior with a binary is intentional.
- No generated Go model for every OpenProject schema. Keep raw maps at the transport boundary; add narrow typed inputs only where validation and CLI ergonomics require them.
- No Homebrew/Scoop/apt package publication in the MVP; archives, checksums, `go install`, and GitHub Releases are sufficient initial targets.
- No changes to `ai-specs-cli`, the Python repository, `main`, or any file outside this change folder during planning.

## Scope of the MVP

### Core API client

Implement all operations in the endpoint inventory in `explore.md`, including lookup collections, work-package availability/collaboration, time entries, memberships, markdown rendering, and form-backed work-package create/update. Keep HAL responses as generic JSON objects so unknown and instance-specific fields survive round trips.

### CLI

Publish the `jinna` binary with compatibility-oriented commands: `health`/`whoami`, `projects`, `statuses`, `types`, `users`, `queries`, `priorities`, `categories`, `versions`, `time`, `memberships`, `render markdown`, `revisions`, and `wp` subcommands. Leaf commands support `--json` and `--env-file`; mutating work-package commands support `--merge-json` and `--dry-run` as in the reference.

### MCP

Add `jinna mcp` as a local stdio MCP server. It exposes explicit named tools corresponding to the supported client operations, uses the same config/auth/client implementation, returns structured/raw JSON without human-readable table formatting, and keeps mutating operations explicit. The server does not contact `/mcp`; it speaks MCP locally while calling APIv3 directly.

### Distribution and documentation

Create a Go module after this plan is authorized, define binary/version naming, add CI tests and cross-builds, and publish release archives for Linux amd64/arm64, macOS amd64/arm64, and Windows amd64. Include an integration guide that compares official OpenProject MCP and local direct API/MCP fallback, plus migration notes from `jinna-pm`.

## Compatibility contract

The Python reference is the behavior oracle, not an implementation dependency. A compatible port must satisfy these invariants:

- Base URLs with or without `/api/v3` normalize to one API root; relative HAL links resolve against scheme/host/port.
- Basic auth sends `apikey:<token>`; Bearer auth sends the token directly.
- Collection parameters use `pageSize`, `offset`, and JSON-encoded `filters` exactly; one call returns one page.
- HTTP errors preserve status code, parsed body (when an object), `message`, and `errorIdentifier`.
- Empty successful responses are represented as an empty JSON object.
- Create uses bootstrap form → merged payload → validation form → dynamic commit POST; update uses GET lockVersion → validation form → dynamic commit PATCH.
- Form validation errors and missing commit/payload links are reported as API errors, and `--dry-run` never commits.
- JSON overlays win over flags/defaults, while `_links` merges by relation key.

## Risks and mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Hypermedia or form behavior is simplified during port | Writes fail or mutate the wrong resource | Contract tests use mock transports and assert exact method/path/body/link behavior before CLI/MCP work. |
| Official MCP and local MCP are confused | Duplicate calls, auth surprises, or unsafe fallback | Document the boundaries; never auto-proxy or auto-switch writes; expose direct API as the deterministic fallback. |
| Raw JSON enables malformed write payloads | Instance validation failures | Keep server-side form validation, `--dry-run`, explicit write tools, and preserve validation errors. |
| Credential leakage in logs/reports | Secret exposure | Redact authorization headers and tokens; never echo env values; test error rendering for redaction. |
| Go target or module path guessed incorrectly | Broken consumers/releases | Resolve canonical remote/module path before `go mod init`; make targets a release acceptance gate. |
| Python behavior has untested CLI edge cases | Migration surprises | Add Go parser/JSON/MCP tests because the reference has no CLI parser tests. |
| API versions vary by instance | Missing fields/operations | Preserve raw HAL fields, resolve links from responses, and document `/api/v3/spec.json`/form-dump as instance truth. |

## Rollback and migration

- The initial release is additive: users can keep using `jinna-pm` while validating `jinna` against a staging instance.
- A release can be rolled back by selecting the previous archive; no server-side schema migration is introduced.
- If a Go operation diverges from the Python reference, disable that CLI/MCP operation in the next patch or revert the binary; do not silently issue a different request.
- Retain the old Python reference as a read-only compatibility oracle until the Go release has passed endpoint, form, error, CLI, and MCP contract tests.
- Deprecation of `jinna-pm` is outside this planning change and requires an explicit migration notice; the Go binary initially uses `jinna` to avoid claiming that old Python entry points are byte-compatible.

## Success criteria

A later implementation is ready for review only when:

1. Every method and endpoint in `explore.md` has a Go test proving request shape and response/error behavior.
2. The CLI parser and JSON mode have contract tests for all command groups, including dry-run/no-commit behavior.
3. The MCP server passes initialize/list/call/error tests and uses the same core client without duplicate HTTP logic.
4. `go test ./...`, formatting, static analysis, and cross-build checks pass in CI.
5. Release artifacts exist for every target, have checksums/version metadata, and do not require Python.
6. Documentation explicitly explains official `/mcp` selection versus direct API/local `jinna mcp` fallback and identifies unsupported operations/non-goals.

## Approval boundary

This Full package was accepted for implementation in the isolated provider worktree. The current publication-preparation task may update the provider module, source imports, tests, docs, CI, and release scripts, but it must not create commits, push, publish a release, open a PR, or modify the Python reference, `ai-specs-cli`, `main`, or unrelated worktrees. GitHub ownership and release decisions are recorded in `release-notes.md`.
