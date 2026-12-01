# Go Navigation & Refactoring with gopls MCP

When the `gopls` MCP server is connected in this workspace, prefer its semantic Go tools over reading files one by one when inspecting or modifying Go functions and types:

1. **Workspace & Package API**: Use `go_workspace` to inspect module layout and `go_package_api` to inspect exported APIs of internal or third-party Go packages (such as `github.com/egoist/mygo/...` or `github.com/oneo-me/onevra/...`) instead of scanning full source files.
2. **Symbol Search & Context**: Use `go_search` to locate types/functions/methods directly and `go_file_context` to inspect intra-package declarations referenced by a file.
3. **Impact Analysis Before Editing**: Before modifying a function signature or symbol definition, call `go_symbol_references` to find all call sites and references across the module.
4. **Immediate Verification**: After editing Go files, call `go_diagnostics` on the modified files to catch type/build/analysis errors right away before running `go test`.
