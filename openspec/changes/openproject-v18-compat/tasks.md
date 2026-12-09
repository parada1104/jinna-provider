# Tasks: `openproject-v18-compat`

- **Requested depth:** tasks-only change note, with no commit, push or PR in this session.
- **Signal depth:** Light. Two endpoint adaptations, plus an intentional removal of an endpoint the server already rejects.
- **Decided depth:** Light (`proposal.md` + `tasks.md`).

## Tasks

- [x] T1 RED/GREEN: `relations list` calls `GET /relations` with the `involved` filter and no longer calls `GET /work_packages/{id}/relations` (`TestWorkPackageCollaborationEndpoints`, `TestReadToolsRequestAndResponseParity`).
- [x] T2 RED/GREEN: the markdown render command and MCP tool no longer exist (`TestParseCommandGroupsAndRequiredArguments`, `TestRunRejectsRetiredMarkdownRendererWithoutRequest`, `TestReadToolRegistryNamesAndAnnotations`, `TestServerNegotiatesInitializeAndListsOnlyExplicitReadTools`). The client method, docs, spec rows and compatibility-matrix row are removed.
- [x] T3 Verification: `go vet ./...`, `go test ./...`, `gofmt -l .`, `scripts/check-secrets.sh`.
