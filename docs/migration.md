# Migration from `jinna-pm`

`jinna` is an additive Go replacement for the Python `jinna-pm` command. Keep the Python reference available while validating the Go binary against a staging OpenProject instance; switch command paths or agent integrations only after read and dry-run evidence is acceptable.

## What stays compatible

- `OPENPROJECT_BASE_URL`, `OPENPROJECT_API_TOKEN`, and `OPENPROJECT_AUTH` keep their names and meanings.
- Basic API-token auth remains the default; use the literal Basic username `apikey`.
- `basic` and `bearer` auth modes remain supported.
- `.env` discovery and explicit `--env-file` override behavior are preserved.
- APIv3 paths, collection parameters (`pageSize`, `offset`, and JSON `filters`), raw HAL+JSON fields, server validation, and dynamic form commit links remain the compatibility boundary.
- `--json` is the machine-readable path and returns the complete raw response, not a narrowed model.
- `--merge-json` overlays custom fields and HAL relations; `--dry-run` stops form-backed writes before their commit request.

Release archives and tags are published at [github.com/parada1104/jinna-provider/releases](https://github.com/parada1104/jinna-provider/releases); the Go module is `github.com/parada1104/jinna-provider`.

## Launcher replacement

| Python path | Go path |
|---|---|
| `jinna-pm ...` | `jinna ...` |
| `python -m openproject_pm_client ...` | `jinna ...` |
| `run-jinna.py ...` | `jinna ...` |
| Python virtual environment/bootstrap helper | No replacement; install the binary directly |

The executable is intentionally named `jinna`, not `jinna-pm`, so scripts can distinguish the Go provider from the Python reference during a staged migration. Do not assume that Python packaging commands, venv detection, or Python module imports exist after migration.

## Command mapping

The public grammar is preserved as follows:

| Python-compatible operation | Go command |
|---|---|
| Health/whoami | `jinna health` or `jinna whoami` |
| Project/status/type/user lookups | `jinna projects list`, `jinna statuses list`, `jinna types list --project P`, `jinna users list --project P` |
| Saved queries | `jinna queries list [--project P]`, `jinna queries show ID`, `jinna queries default [--project P]` |
| Priorities/categories/versions | `jinna priorities list`, `jinna categories list --project P`, `jinna versions list --project P` |
| Time and membership | `jinna time list`, `jinna time show ID`, `jinna memberships list [--project P]` |
| Markdown and revision | `jinna render markdown --text TEXT`, `jinna revisions show ID` |
| Work-package read | `jinna wp list --project P`, `jinna wp show ID`, `jinna wp activities ID`, `jinna wp available-projects ID`, `jinna wp relation-candidates ID`, `jinna wp available-watchers ID`, `jinna wp revisions ID` |
| Watchers and relations | `jinna wp watchers {list,add,remove} ...`, `jinna wp relations {list,add,remove} ...` |
| Create form | `jinna wp form-dump-create --project P` |
| Work-package create/update | `jinna wp create ...`, `jinna wp update ID ...` |

See [`operations.md`](operations.md) for every API path, default page size, option, and example.

## Recommended migration sequence

1. **Pin a binary.** Install a repository-approved release archive or build from source, then record `jinna version` output. Keep the Python environment untouched.
2. **Use a staging instance.** Copy the existing URL and auth mode, but inject a staging token through the environment or an explicit local env file. Do not copy a token into a command argument or checked-in file.
3. **Verify identity.** Run `jinna health --json` and compare the user and instance behavior with the existing Python command.
4. **Compare reads.** Run representative project, query, work-package, time, membership, relation, and revision reads with `--json`. Compare raw fields and links rather than human table formatting.
5. **Exercise filters and pages.** Use the same `pageSize`, `offset`, and JSON filter array. Remember that the Go client returns one page and does not silently auto-page.
6. **Inspect forms.** Run `wp form-dump-create --project P --json` and inspect custom fields and available links. Confirm that instance-specific form schemas survive unchanged.
7. **Dry-run writes.** Run representative `wp create ... --dry-run --json` and `wp update ID ... --dry-run --json`. Confirm the validated form and validation errors before enabling a commit.
8. **Enable writes explicitly.** Remove `--dry-run` only after an operator reviews the target, payload, permissions, and returned dynamic commit link. Keep the operation's stderr/stdout evidence.
9. **Update automation.** Replace the launcher and command prefix in scripts, preserve `--json`, and treat exit code `2` as usage/configuration failure and `1` as API, validation, network, or output failure.
10. **Choose MCP separately.** For an agent host, evaluate the official OpenProject `/mcp` endpoint first when available and sufficient. Configure local `jinna mcp` only when it is the explicit choice or deterministic fallback; never configure a hidden automatic switch.

## Environment migration

A compatible env file can be reused after checking its permissions:

```dotenv
OPENPROJECT_BASE_URL=https://openproject.example.test
OPENPROJECT_API_TOKEN=<token>
OPENPROJECT_AUTH=basic
```

The Go loader reads process values, then missing values from the current-directory `.env` and executable-directory `.env`, and finally applies an explicit `--env-file` as the highest-precedence source. This means an explicit file can override an inherited token or URL, while an implicit `.env` cannot override an exported shell variable. Use:

```bash
jinna health --env-file ./staging.env --json
```

The `OPENPROJECT_BASE_URL` may include `/api/v3`; the client normalizes exactly one suffix. Invalid URL credentials, query strings, fragments, missing values, and unsupported auth values fail before an HTTP request.

## Write differences worth checking

The Go implementation keeps the safety-critical form behavior explicit:

- create performs bootstrap form, validation form, then a server-provided dynamic commit POST;
- update gets `lockVersion`, validates the form, then uses the form's dynamic commit PATCH;
- JSON overlay values win over flags/defaults, with `_links` merged by relation;
- no commit is attempted in dry-run mode;
- a missing payload, validation error, lock version, or commit link is an error;
- writes are never automatically retried.

Do not replace these sequences with guessed `/work_packages` requests. OpenProject's form links and custom fields are instance-specific.

## Rollback and coexistence

Migration is reversible because it does not require a server-side schema migration:

- retain the Python reference and its environment until the Go path is accepted;
- restore the prior script/container/module version or previous verified `jinna` archive if the new binary diverges;
- disable only the affected Go CLI/MCP operation while investigating, rather than silently issuing another request;
- inspect OpenProject history before correcting a mutation; a binary rollback cannot undo a successful server-side write.

If the official MCP endpoint fails, do not automatically replay that operation through local `jinna mcp` or direct CLI. A human or calling integration must select the fallback and review the request, because duplicating a write can create a second mutation.

Deprecating `jinna-pm` requires a separate migration notice and owner decision. This guide does not remove or modify the Python reference.
