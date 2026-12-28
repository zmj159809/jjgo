# Go Navigation & Refactoring with gopls MCP

Use `gopls` MCP selectively for semantic tasks where text search or reading source files falls short. For routine code reading, diffs, and code review, prefer built-in `read_file` and `batch_search` (lower latency, no lazy-schema or spill overhead).

## When to Use `gopls`

1. **Ambiguous References & Signature Changes (`go_symbol_references`)**: Use for short/common names, struct fields, or interface methods (`T.M`) where text search produces false positives, or before changing a shared signature across packages. Use `batch_search` (starting with `count` / `files_with_matches`) for unique identifiers.
2. **Large External Package APIs (`go_package_api`)**: Use to inspect exported APIs of large third-party packages (such as `github.com/egoist/mygo/...` or `github.com/oneo-me/onevra/...`) without reading dependency source files.
3. **Quick Type/Build Diagnostics (`go_diagnostics`)**: Optionally run on modified files after Go edits for fast feedback before running tests.
4. **Semantic Renames (`go_rename_symbol`)**: Use for cross-package symbol renames (not for read-only reviews).

## When to Skip `gopls`

- Do **not** use `go_file_context` instead of `read_file`: it omits function bodies needed for bug review, includes verbose stdlib docs, and often outputs more bytes than the source file itself.
- Do **not** use `go_workspace` or `go_search` when `go.mod`, `read_file`, or `batch_search` already answers the question.
- Note: `.agents/plugins/gopls-mcp/mcp_config.json` launches `gopls mcp` without `-tags mygo_nowebview`, so `go_diagnostics` complements—but never replaces—`go tool mygo vet .`, targeted `go test -short ./...`, and `go build -tags mygo_nowebview .`.
