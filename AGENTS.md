# jjgo Agent Instructions

Source of truth for architecture: [ARCHITECTURE.md](ARCHITECTURE.md). Read it before cross-module changes to confirm layering and security boundaries.

## Architecture Sync (Mandatory)

Update `ARCHITECTURE.md` **in the same task and commit** whenever a change affects architecture.

- **Trigger:**
  1. Layout/entrypoints: add, delete, rename, or split top-level dirs, `internal/*` packages, executables (`main.go` startup flags, `scripts/*` tools).
  2. Package dependencies: non-test `import "jjgo/..."` additions/removals, cross-layer moves, or new coordinator packages.
  3. Core runtime flows: `--at-op` atomic snapshots, `op_heads` file watching, `ProjectUIState` read/write and guard concurrency, background-to-UI generation checks, or `--jjgo-partial-editor` protocol.
  4. External boundaries/storage: `jj`/`git` subprocess runner and process-tree cleanup, CLI args/fileset escaping, `os.Root` workspace sandbox, `refs/jjgo/review` schema, config/cache path resolution, or build tags (e.g. `mygo_nowebview`).
- **Skip:** Single-package bug fixes, UI style/copy tweaks, routine subcommand wrappers, or tests that do not alter layout, dependency graph, core flows, or invariants.
- **Accuracy:**
  1. Check source first (never guess):
     ```powershell
     go list -e -buildvcs=false -tags mygo_nowebview -f '{{.ImportPath}} -> {{join .Imports ", "}}' . ./internal/... ./resources ./scripts/release
     ```
  2. Match all identifiers verbatim (paths, packages, types, functions, CLI flags, Git refs, config fields, build tags).
  3. Document only active architecture: remove obsolete modules/flows; no roadmaps, changelogs, or filler.
  4. Cross-check against `jj diff` or `git diff` before delivery.

## User-Facing Features & Docs Sync (Mandatory)

Update `README.md`, `README.en.md`, and `docs/` (`docs/index.html`, `docs/app.js`, and `docs/styles.css` if needed) **in the same task and commit** for user-visible changes.

- **Trigger:**
  1. Features/UX: add, remove, or significantly change main views, Diff/preview modes, partial selection/commit flows, read-only/editable boundaries, command palette, shortcuts, or major dialogs.
  2. Appearance/preferences: add/remove theme presets (`internal/theme` `Presets()`), window backdrop modes, or user-visible preferences.
  3. Requirements/commands/version: minimum Go/`jj`/Git versions, build tags, `Makefile` targets, install/storage notes, or `mygo.json` version.
- **Skip:** Internal refactors, bug fixes, perf optimizations without new user flows, tests, or minor style/copy tweaks.
- **Accuracy:**
  1. Verify against `internal/theme/theme.go`, `internal/i18n/`, `internal/config/config.go`, `Makefile`, and `mygo.json`.
  2. Keep `zh` and `en` in sync across `docs/app.js`, `README.md`, and `README.en.md` (matching sections, anchors, versions, requirements, commands, shortcuts, and top language links). Keep `<picture>` theme tags aligned (`README.md`: `docs/images/zh-dark/` and `docs/images/zh-light/`; `README.en.md`: root `docs/images/` for dark and `docs/images/en-light/` for light), and verify every referenced image path exists on disk. For theme presets, also update `docs/index.html` options and `docs/styles.css` `[data-theme="..."]` variables.
  3. Re-record all four locale/theme asset sets (`en-dark` at `docs/images/`, plus `en-light/`, `zh-dark/`, `zh-light/`) via `make docs-assets` (or `JJGO_CAPTURE_DOCS=1`) when needed, keeping `docs/app.js` `resolveMediaPath` and `docs/index.html` initial `src` aligned with the layout. Never hand-edit or fabricate screenshots.

## UI Change Visual Confirmation (Mandatory)

For any **UI change**, share a **sketch before coding** and **real rendered image(s) after coding** for user confirmation. Text alone is never sufficient.

- **Trigger:**
  1. Layout/structure: add, delete, or adjust main views, titlebar, toolbar, sidebar, status bar, dialogs, popups/menus, or panels (size, spacing, alignment, grouping, hierarchy).
  2. Styling/materials: typography, colors, icons, borders, radii, shadows, theme presets, or window backdrop materials (classic and Liquid Glass).
  3. Key states: empty, loading, disabled, error/conflict, selected/hovered, split/unified Diff, or partial-selection highlights.
- **Skip:** Pure internal refactors, non-UI fixes, CLI/Git/review/config backend changes, tests, or edits with no visible pixel/visual interaction impact.
- **Rules:**
  1. **Sketch first.** Before editing UI code, generate a PNG sketch labeled `「改动前草图」`, display it directly in the conversation, and wait for user confirmation.
     - Prefer Python with Pillow. Alternatively, render HTML/CSS in a browser and capture a PNG screenshot. Run the drawing script or browser capture to produce the image.
     - Render at least at 2× the intended display resolution. Use a font that supports Chinese, such as Noto Sans CJK SC.
     - Show the proposed colors, typography, corner radii, borders, control layout, spacing, visual hierarchy, interaction states, and relevant material effects.
     - When proposing multiple designs, show them side by side at the same scale for comparison.
     - ASCII art, text descriptions, Markdown tables, and source code alone cannot substitute for the rendered PNG.
  2. **Real renders after:** Export PNGs via `ui.Tester` headless rendering (see `internal/uiapp/docs_assets_test.go`) or real window screenshots; never hand-edit or fabricate images.
  3. **Cover key states:** Include comparisons/states when relevant (themes, light/dark, expanded/collapsed, before/after).
  4. **Keep repo clean:** Save temporary sketches/previews in the session scratch dir or OS temp dir, never in repo root or `docs/images/` (use `make docs-assets` for website assets).
  5. **Confirm before closing:** Show or link the generated images directly in the delivery reply. If rendering is blocked by the environment, state the exact reason and blocker; never skip silently.

## Repo Constraints

- This repo uses `.jj`; prefer `jj` commands for VCS operations.
- `dev-docs/` is gitignored local notes; never link to it from `README.md`, `ARCHITECTURE.md`, or public docs.
- After Go edits, run `go tool mygo vet .`, targeted `go test -short ./...`, and `go build -tags mygo_nowebview .`.
