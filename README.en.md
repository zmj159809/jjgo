<p align="center">
  <img src="resources/icon.svg" width="56" height="56" alt="jjgo icon">
</p>

<h1 align="center">jjgo</h1>

<p align="center">
  <strong>Cross-platform native Jujutsu desktop client built with Go and MyGo (Windows / macOS / Linux)</strong>
</p>

<p align="center">
  Brings DAG graphs, Change IDs, workspaces, refs, diffs, code review, GitHub Pull Requests, and operation time travel into one undoable desktop workbench.
</p>

<p align="center">
  <a href="README.md">中文</a> · <strong>English</strong>
</p>

<p align="center">
  <a href="https://github.com/zmj159809/jjgo">GitHub</a> ·
  <a href="https://zmj159809.github.io/jjgo/">Docs</a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#features">Features</a> ·
  <a href="ARCHITECTURE.md">Architecture</a> ·
  <a href="#keyboard-shortcuts">Shortcuts</a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/jjgo"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center">
  <a href="https://zmj159809.github.io/jjgo/" title="jjgo docs">
    <picture>
      <source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/hero-main.png">
      <img src="docs/images/hero-main.png" width="720" alt="jjgo main window">
    </picture>
  </a>
</p>

> All screenshots and GIFs are captured from the real MyGo UI via `ui.Tester` with no mockups.

## Why jjgo

- **Real Jujutsu semantics**: Every mutation invokes the `jj` CLI. Command previews, error messages, and operation logs reflect actual repository state.
- **Workflow-oriented layout**: Log, Working Copy, Compare, Operations, Files, and Conflict share one project state and refresh generation instead of acting like disconnected pages.
- **Clear boundaries for risky actions**: Rewrites, remote deletions, review syncs, and operation restores include confirmations, command previews, or MergeGuard checks.
- **Zero working-copy pollution for reviews**: Review records live under `refs/jjgo/review` and are never checked out into the working tree.
- **True native desktop app**: MyGo GPU UI, lightweight in-repo UI kit, Windows integrated titlebar, multi-project tabs, file editor, and native dialogs without wrapping the app in a WebView.

## Demos

| Instant Revset Filtering | Switching Across Six Views |
| --- | --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/demo-revset.gif"><img src="docs/images/demo-revset.gif" alt="Revset demo"></picture> | <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/demo-views.gif"><img src="docs/images/demo-views.gif" alt="View switching demo"></picture> |

| Named Revset Favorites | Global Command Palette |
| --- | --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/demo-revset-favorites.gif"><img src="docs/images/demo-revset-favorites.gif" alt="Revset favorites demo"></picture> | <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/demo-command-palette.gif"><img src="docs/images/demo-command-palette.gif" alt="Command palette demo"></picture> |

| Removing Recent Repository History |
| --- |
| <picture><source media="(prefers-color-scheme: light)" srcset="docs/images/en-light/demo-recent-history.gif"><img src="docs/images/demo-recent-history.gif" alt="Recent history removal demo"></picture> |

## Contents

- [Quick Start](#quick-start)
- [Features](#features)
- [Common Workflows](#common-workflows)
- [Screenshots and Demos](#screenshots-and-demos)
- [Keyboard Shortcuts](#keyboard-shortcuts)
- [Data, Review, and Security](#data-review-and-security)
- [Architecture and Layout](#architecture-and-layout)
- [Development and Testing](#development-and-testing)

## Quick Start

Download the [v1.0.0-beta.1 prerelease](https://github.com/zmj159809/jjgo/releases/tag/v1.0.0-beta.1) to try the updated interface and AI commit descriptions.

### Release 0.7.0

| Platform | Installation |
| --- | --- |
| Linux x86-64 | Requires GTK 4.14+. Install `.deb` or `.rpm` via your package manager, or extract `.tar.gz` to a writable directory and run `./jjgo`. On Arch, extract `PKGBUILD.zip` next to the matching `.tar.gz` and run `makepkg -si`. |
| Windows x64 | Run `-setup.exe`, or extract `-portable.zip` and launch `jjgo.exe`. Not yet Authenticode-signed. |
| macOS 13+ Apple Silicon | Open `.dmg` and drag `jjgo.app` to Applications, or extract `.zip`. Uses ad-hoc signing without notarization, so macOS may block first launch. |

Verify downloads against the accompanying `SHA256SUMS`. Linux arm64, Windows arm64, and macOS Intel are currently cross-compile checked only.

### Requirements

- **Go** `1.27.3+` (source builds only), matching [go.mod](go.mod).
- **MyGo** `v1.0.0-beta.19` (pinned in `go.mod`); requires **macOS 13+** or **Linux GTK 4.14+** (Windows x64 supported).
- **Jujutsu** `jj 0.47+` on `PATH` or configured under Preferences -> Jujutsu.
- **Git** for remotes, plain Git repo detection, and review ref storage.

When launched from a desktop icon, jjgo preserves the existing `PATH` and also searches common Cargo, Homebrew, Linuxbrew, WinGet, Git for Windows, and GitHub CLI install locations.

### Run from Source

```powershell
make run
# or
go run -tags mygo_nowebview .
```

### Build and Package

```powershell
# Standard binary: build-<os>/jjgo(.exe) (Windows outputs to build-win/jjgo.exe and copies to build/jjgo.exe; Linux/macOS use build-linux/jjgo and build-darwin/jjgo)
make build

# Windows GUI binary without console window
make build-gui

# Raw MyGo platform package output
make package

# GitHub Release installers, portable archives, and SHA256SUMS
make release

# Signed GitHub Release artifacts (reads gitignored .env.release.local or env vars)
make release-signed
```

### Maintainer Three-Platform Release Build

**Use your own Apple Silicon Mac.** Enable Remote Login with your existing SSH account. Install Command Line Tools and Go on the Mac, and prepare `makensis` plus your local updater signing key on Linux or Windows. Defaults to SSH alias `mac`; see [macbuilder guide](scripts/macbuilder/README.md).

```sh
make release-all
(cd build/release && sha256sum -c SHA256SUMS)
```

The host (Linux or Windows) sends the current `jj @` snapshot including tracked working-copy changes. The Mac builds, ad-hoc signs, verifies, returns artifacts, and cleans up. Update signing runs on the host. Mac Go build and module caches are reused by default; pass `MACOS_KEEP_CACHE=0` to use temporary caches, or `MACOS_SSH=user@mac.local` for another host.

**Importing existing macOS artifacts manually.** Extract the macOS DMG, ZIP, update archive, and `SHA256SUMS` built from the same commit and version into a separate directory, then run:

```sh
make release-signed PLATFORM=linux/amd64,windows/amd64,darwin/arm64 MACOS_RELEASE_DIR=/path/to/extracted-macos
(cd build/release && sha256sum -c SHA256SUMS)
```

Verify the three `update-*.json` manifests and upload `SHA256SUMS` plus every listed file to GitHub Releases. The current prerelease tag is `v1.0.0-beta.1`.

## Features

### 1. Commit Graph and Revsets

- Multi-lane DAG graph showing Commit ID, shortest unique Change ID prefix, author, timestamp, summary, file count, conflict, immutable, root, and divergent status.
- High-contrast pill badge, left accent rail, and node halo for **current working copy `@`**.
- Built-in `all()`, `mine()`, `conflicts()`, `::@`, and default log presets with fuzzy search, `diff_contains()` content search (`Diff` toggle), and explicit `revset:` escaping. The `Revset` button only executes on click or Enter.
- Per-repository named **Revset favorites** (create, edit, delete) with active-expression indicators.
- Bookmark ancestry quick filter, pagination, load-all, and external `op_heads` watching.
- Context menu actions: new, edit, describe, copy Change ID, create workspace, compare, history, evolution, split, squash, rebase, duplicate, absorb, format (`jj fix`), reverse change (`jj revert`), bookmarks, tags, and abandon. `jj fix` targets the selected mutable non-root revision and mutable descendants; `jj revert` also works on immutable commits and writes the reverse change on `@`. Both preview affected revisions and exact commands before running.

### 2. Drag-and-Drop and Multi-Parent Merges

- Drag a mutable commit onto a target commit to choose:
  - Rebase onto target: `jj rebase -r <source> -o <target>`
  - Rebase with descendants: `jj rebase -s <source> -o <target>`
  - Insert after target: `jj rebase -r <source> -A <target>`
  - Insert before target: `jj rebase -r <source> -B <target>`
  - Squash into target: `jj squash --from <source> --into <target>`
  - Multi-parent merge: `jj new <target> <source...>`
- Selecting 2 commits shows compare and merge actions; selecting 3+ shows N-parent merge (`Ctrl+M`, or `Cmd+Shift+M` on macOS).
- Supports auto-scroll, `Esc` cancel, immutable/root source protection, session-scoped last-action memory, and MergeGuard.

### 3. Working Copy and Partial Changes

- Edit descriptions and run `describe`, `commit`, `new`, `edit`, `squash`, `split`, `rebase`, `duplicate` (target dialog with `-o`/`-A`/`-B`, defaulting to `@-`), `absorb`, `restore`, and `abandon`.
- Working-copy file tree supports select-all, **tri-state folder/file checkboxes** (all / partial / none), single-file restore, restore-all, and mixed full-file plus partial-line commits.
- Smooth split Diff supports **dual-side line-level selection** synced with the tri-state tree and inline chunk revert (`>>`, with confirmation dialog and opt-out setting). Full-file single-chunk revert updates optimistically and queues `jj restore` (`--jjgo-partial-editor`) in FIFO order so every click produces a real undoable operation (`Ctrl+Z` / `jj undo`).
- Dedicated partial-operation dialog supports bulk **Split, Squash, or Restore** by hunk or line.
- **AI commit description drafts** (off by default): on-demand single-turn, non-streaming generation in both Working Copy and the Describe dialog. Use `OpenAI-Compatible` (`/chat/completions`) or `Anthropic Messages` (`/messages`) with official services, custom gateways, or Ollama. Includes scope hints (all / selected files / partial or mixed / invalidated), memory-only send preview, sensitive-file filtering (`.env`, `*.key`/`*.pem`, etc.), source-side private-key range checks, secret redaction (`[REDACTED_SECRET]`), bounded diff budgets (16–128 KiB, default 32 KiB), cancel, and one-click revert to pre-generation text without auto-writing to the repo.
- Risky actions preview full `jj` commands; stale operations block writes to avoid mutating an outdated snapshot.
- Divergent Change IDs display a dedicated banner to switch kept revisions, compare variants, or abandon a specific divergent commit.

### 4. Workspaces, Bookmarks, and Tags

- Sidebar, graph row badges, top switcher, and status bar stay synced across all Jujutsu workspaces.
- Create workspaces via `jj workspace add` from bookmarks, commits, context menus, or the command palette.
- Open workspace directories in new tabs and delete non-default/non-current workspaces (falling back to `workspace forget` with a cleanup hint on older `jj`).
- Hierarchical `/` bookmark folders with lightweight ancestry filtering, create, rename, track, untrack, and delete.
- Local and remote tags with matching names collapse into one row showing **Local / Remote / Local + Remote / Synced / Unsynced / Deleted locally**.
- Filter tags by remote, push single or batch tags (`-t`), and track/untrack per remote; local-only `@git` tracking refs are hidden by default.

### 5. Arbitrary Compare and File Preview

- Search Change IDs, Commit IDs, bookmarks, or revsets across `all()` for From / To targets with one-click swap.
- Path filter (`Ctrl+F`) and status filter (`All` / `M` / `A` / `D` / `R/C`).
- **Log view diff is read-only** (badged accordingly); viewing `@` in Log offers a one-click jump to Working Copy reusing the loaded diff.
- Smooth split diff (collapsible unchanged lines in full-file mode, word-level highlights, hunk counts and stepping), unified diff, rendered preview, side-by-side preview, ignore-whitespace (`-w`), and external diff (`ui.diff-editor` tool name or JSON command array from repo/user config).
- Controlled previews for Markdown, structured text, JSON, TOML, SVG, PNG, and JPEG.
- Toggleable inline Blame showing **Change ID, author, and timestamp** with zero vertical overhead when off; clicking a Change ID jumps directly to that revision in Log.
- File context menu supports file history (follows `R`/`C` renames/copies up to 20 hops, paginated in batches of 200), line blame, and change evolution.
- Per-file actions for added, deleted, renamed, copied, and binary files.

### 6. Workspace Files and Editor

- `Alt+5` opens the repository file browser; `Ctrl+S` saves the active file.
- Create files/folders, copy/paste, rename, delete, copy absolute path, reveal in folder, or open in the system editor.
- Multi-tab editor preserves scroll, selection, and dirty state across view switches.
- Closing unsaved tabs offers Save, Discard, or Cancel; read-only and binary files are clearly labeled.

### 7. Code Review and MergeGuard

- Automatically identifies non-self commits with **Unreviewed / Pending / Confirmed / Stale** states.
- Per-file reviewed checkboxes, reviewed counts, notes, and overall progress.
- Detects stale reviews when commit contents change and lets you compare against the last reviewed commit.
- Exports Markdown summaries and pushes review refs standalone or alongside Push.
- MergeGuard warns about unconfirmed non-self changes before merge, rebase, or squash.
- Stored in `refs/jjgo/review` without touching working-tree files.

### 8. GitHub Repositories and Pull Requests

- Clone and open repositories from your GitHub list or `owner/repo` / HTTPS / SSH URLs.
- Supports `gh` CLI authentication and cross-platform OS credential storage for PATs (Windows DPAPI, macOS Keychain, Linux Secret Service), displaying `gh CLI` login separately from the 5-state saved-credential badge (Not saved / Saved / Needs unlock / Unavailable / Pending cleanup).
- PR list supports Open / Closed / All filtering, pagination, check summaries, and opening in browser.
- Checking out a PR creates a new working copy parented at the PR head without overwriting local descriptions.
- Creating a PR pushes the source bookmark first, then collects base branch, title, and body.
- Update remote URLs in the remotes dialog after repository rename or transfer.

### 9. Operation Time Travel and JJ Console

- `Alt+4` opens Operations defaulting to **By Day** and loads the latest 100 `jj op log` entries on demand; paging past the oldest batch auto-fetches the next 100, and Load All fetches down to root. New operations prepend incrementally after multi-batch loads.
- Grouping by Day / Week / Month / All with pagination controls and 25 / 50 / 100 rows per page.
- Option to hide automatic working-copy snapshots while preserving bucket and page position.
- Inspect `jj op show` details, run `op restore` or `op revert`, abandon individual operations, abandon history up to an operation, or clean all (`jj op abandon -- ..@-`) with mandatory danger confirmation and optional `jj util gc --expire=now`. Without GC, the previous HEAD is cached for in-page undo via `jj op integrate` before leaving the view.
- Bottom JJ console records key commands, duration, exit code, and output without polluting logs with queries or dry-runs.

### 10. Conflicts, Doctor, and Desktop Integration

- Full-file three-pane conflict editor (Ours / Result / Theirs) with collapsible/resizable sidebar (tree/flat toggle, path search, All/Unresolved/Resolved filters, type badges, directory counts), GoLand-style dual Bezier ribbons, collapsible unchanged context, line-level selection, block accept (`»`/`«`), `:ours`, `:theirs`, `:editor`, external merge tool, and file navigation.
- GoLand-aligned non-binary conflict handling: `Add/Add`, `Mod/Del` (including empty-file Mod/Del, defaulting to a decision card with card/3-way toggle and discard-draft confirmation when returning with unsaved edits), `(no terminating newline)` (`No EOL`), 3+ sided conflicts (side-selector tabs plus explicit **Use Base** / **Whole file: Use Base** buttons), and `+x` executable-bit toggle. Unsupported conflict kinds display details and an external merge-tool fallback.
- Draft protection when switching, closing, or discarding unsaved conflict edits.
- JJ Doctor checks author name, email, and remotes with add, edit URL, rename, and delete actions.
- Native `WindowShell` chrome with Windows integrated titlebar (app menu, preferences shortcut, multi-project tabs, drag/double-click maximize) and macOS transparent material integration.
- Incremental refresh via `op_heads` watching after external `jj` commands.
- Welcome view supports opening local repos, GitHub import, JJ initialization, and removing recent history entries.

### 11. Themes, Fonts, Scaling, and Bilingual UI

- **9 theme presets**: System (JetBrains Dark / Light), 3 Liquid Glass themes (`Auto`, `Light`, `Dark`), and 5 classic presets (`JetBrains Dark`, `JetBrains Light`, `Catppuccin Mocha`, `Tokyo Night`, `Nord`).
- Five live-previewed **window backdrop materials** on Windows and Linux for Liquid Glass themes (`Auto`, `Mica`, `Acrylic`, `In-Window Glass`, `Opaque`), keeping Log, Diff, and editor surfaces opaque.
  - Linux detects `ext-background-effect-v1` on Wayland (verified on niri 26.04) and `_KDE_NET_WM_BLUR_BEHIND_REGION` on X11.
  - macOS offers `Mica Alt`, `Acrylic`, `Mica`, and `In-Window Glass`. Respects system Reduced Transparency across all platforms.
- Independent UI and monospace font stacks/sizes, 80%–150% global zoom, and Compact / Standard / Comfortable row density.
- 6-tab Preferences: Appearance, Fonts, Jujutsu (including chunk-revert confirmation toggle), Integrations (GitHub credential state, AI profile management, and privacy disclosure), Shortcuts, and About (auto-updater, mirror speed testing, custom HTTPS mirror prefix, direct GitHub fallback).
- **Manage AI profiles.** Open Settings → Integrations → Manage AI Profiles to add, edit, or delete named profiles. Each profile owns its protocol, address, credential, and last selected model. Profiles can share an address and use different keys. Choose OS storage and save the profile to reuse the key after restart. Upgrades move the existing settings and saved credential into Default Profile. Deleting a profile clears its credential. Retry cleanup in the manager if the system store is temporarily unavailable.
- **Choose an AI model.** Select a profile under AI Commit Description to load its models automatically (`GET …/models`). Use the arrow to search and select, refresh the list, or type a model ID. Save Settings to restore this choice on restart. For Ollama use `http://localhost:11434/v1`. Additional instructions, recent subject style, existing descriptions, redaction, diff budget, and timeout are shared across profiles.
- **Test an AI connection.** Save the service profile, then open Test Connection in the profile manager. The dialog prefills the saved model when available. Choose a model from the service list or type its ID. The temporary choice applies to probes in that dialog. Commit descriptions continue to use the saved model.
- **LAN endpoints.** On a trusted network you can use a private IP such as `http://192.168.1.10:3425/v1`. LAN HTTP connects directly and requires a key. Traffic is unencrypted. Use HTTPS for public endpoints. Session-only keys expire when you quit.
- **Review the draft.** Confirming a preview rechecks credentials. If your selection expires, select changes again or explicitly choose all changes. If the selection or target revision changes after generation, cancel, regenerate, or confirm reuse before committing or saving the working copy description.
- **Auto-updater** verifies Ed25519 signatures and SHA-256 checksums for full archives and delta patches. Prereleases track newer matching prereleases or stable releases; stable installs receive stable updates only. System-managed installs under `/opt` should be upgraded via the package manager.
- Live Chinese / English switching, searchable shortcuts, accessibility labels, and debounced atomic persistence for preferences, favorites, layouts, and 9 split ratios.
- Concurrent `diff --summary` / `diff --stat` loading, diff caching, and cached sidebar/review/op-log pagination.

## Common Workflows

### Review Someone Else's Changes

1. Filter Log by `Unreviewed`, `Pending`, `Confirmed`, or `Stale`.
2. Mark status, check off reviewed files, and save notes in the review panel.
3. Compare against the last reviewed commit when stale, export Markdown, or sync review refs.

### Groom Local Commits

1. Select files in Working Copy or hunks/lines in Diff.
2. Run Split, Squash, Restore, or drag-and-drop rebase.
3. Confirm the `jj` command preview; undo anytime with `Ctrl+Z`.

### Create an Isolated Workspace

1. Pick Create Workspace from a bookmark, commit menu, or command palette.
2. Enter name, target revision, and directory.
3. Open it in a new tab directly from the sidebar.

### Time-Travel with Operations

1. Open Operations (defaults to By Day, latest 100 entries; auto-loads more at the end or via Load All).
2. Locate the target operation and inspect `op show`.
3. Run Restore or Revert after confirming the impact.

### Push Code, Tags, and Reviews

1. Press `Ctrl+Shift+K` to open Push.
2. Select remote, bookmarks, or tags and review `--dry-run`.
3. Optionally push review records alongside code; review push failures never roll back pushed code.

## Screenshots and Demos

Real screenshots and GIFs live in [docs/images](docs/images) (`en-dark` at the root for compatibility, plus `en-light/`, `zh-dark/`, and `zh-light/`). The docs site switches assets automatically with language and light/dark theme.

| Asset | Description |
| --- | --- |
| `hero-main.png` / `screenshot-main.png` | Main log, workspaces, refs, and diff |
| `demo-revset.gif` | Revset search and graph filtering |
| `demo-views.gif` | Switching across Log, Working Copy, Compare, Operations, and Files |
| `demo-revset-favorites.gif` | Revset favorites menu and dialog |
| `demo-command-palette.gif` | Global fuzzy command palette |
| `demo-recent-history.gif` | Removing recent repository history on Welcome |
| `view-*.png` | Core view screenshots (including `view-conflict.png`) |
| `view-code-review.png` | Code review status, notes, and file progress |
| `dialog-*.png` / `welcome-recent.png` | Dialog and Welcome screenshots |
| `workspace-tracking.png` | Light/dark workspace tree status badges (`TestCaptureWorkspaceTracking`) |

Regenerate all four locale/theme variants from real `ui.Tester` output via [docs_assets_test.go](internal/uiapp/docs_assets_test.go):

```powershell
make docs-assets
```

This target sets `JJGO_CAPTURE_DOCS=1` using the platform shell on Windows, macOS, and Linux.

## Keyboard Shortcuts

Shortcuts below use Windows/Linux bindings. On macOS, `Ctrl` maps to `Cmd`, `Alt` maps to `Option`, and N-parent merge uses `Cmd+Shift+M` to preserve system `Cmd+M` minimize.

| Shortcut | Action |
| --- | --- |
| `Alt+1` / `Alt+2` / `Alt+3` / `Alt+4` / `Alt+5` | Log / Working Copy / Compare / Operations / Files |
| `Ctrl+Shift+A` / `Ctrl+P` | Global fuzzy command palette |
| `Ctrl+,` | Preferences |
| `Ctrl+F` | Focus log search / revset, or file filter in Compare |
| `Alt+Up` / `Alt+Down` | Previous / next diff hunk (Log / Working Copy / Compare) |
| `Ctrl+S` | Save current workspace file |
| `Ctrl+K` | Jump to Working Copy |
| `Ctrl+N` | New change based on selection |
| `Ctrl+M` | Create N-parent merge |
| `Ctrl+D` | Compare two selected commits or pinned base |
| `Ctrl+T` | Fetch all remotes |
| `Ctrl+Shift+K` | Open Push preview |
| `Ctrl+Z` | Undo |
| `Ctrl+Y` / `Ctrl+Shift+Z` | Redo |
| `F5` | Refresh repository |

## Data, Review, and Security

- Portable builds store config, cache, and logs under `data/` beside the executable; `go run` / `go test` use the working or temp directory.
- Managed installs and read-only directories use OS user config/cache directories under `jjgo`. Linux `~/.local/jjgo.app` is treated as a managed install.
- **Linux legacy users should back up `~/.local/jjgo.app/data/` before reinstalling.** MyGo's `install.sh` replaces the app directory. On launch, jjgo copies missing `config.json` and `reviews/*.json` into the user config dir while preserving originals and skipping existing/migrated files.
- Config writes coordinate atomically via `config_revision` and a cross-process lock; corrupt configs are never silently overwritten. Failed migrations make config read-only for the session and retry next launch.
- **Cross-platform credential isolation & AI privacy boundaries**: GitHub PATs and AI API keys are authorized independently. Each AI profile owns its credential, which is bound to its protocol and canonical endpoint. Windows keeps DPAPI (preserving legacy `encrypted_github_pat` compatibility), macOS calls local Keychain via `purego`, and Linux accesses the local Secret Service session bus via `godbus/dbus/v5`. AI credentials resolve from one selected source (session-only / env var / OS store / loopback keyless). Generation requests exclude unsaved drafts, author email, absolute repo paths, and local op IDs, and disable 3xx redirects and automatic retries.
- Removing a recent repository on Welcome never deletes files on disk.
- Legacy `data/reviews/<repo_hash>.json` migrates to Git refs on repo open with a `.migrated` backup.
- `refs/jjgo/review` lives as Git objects outside the working copy.
- **Do not run `git checkout refs/jjgo/review`** in a working copy; it may clear tracked files and snapshot deletions.

Inspect review data safely:

```powershell
jj git root
git ls-tree -r --name-only refs/jjgo/review
git show refs/jjgo/review:<reviewerKey>/<ChangeID>.json
git log --stat refs/jjgo/review
```

Export to a temp directory:

```powershell
mkdir C:\temp\jjgo-reviews
git archive refs/jjgo/review | tar -x -C C:\temp\jjgo-reviews
```

## Architecture and Layout

`jjgo` uses a four-layer unidirectional architecture: `main.go` handles entrypoints, updater wiring, and window assembly; `internal/uiapp` hosts MyGo 1.0 retained signal-driven views and multi-project state; `internal/workspace` and `internal/review` coordinate `--at-op` atomic snapshots, watching, and `refs/jjgo/review`; foundational packages (`internal/ai`, `internal/jj`, `internal/config`, `internal/secret`, `internal/github`, `internal/preview`, `internal/theme`, `internal/icons`, `internal/uikit`, `internal/updater`, `internal/i18n`, `resources`) stay acyclic.

See [ARCHITECTURE.md](ARCHITECTURE.md) for the full directory tree, dependency graph, core flows, and invariants.

## Development and Testing

```powershell
# Fast tests (parallel recommended)
go test -short ./... -parallel 8

# All tests
make test

# Targeted suites
make test-core
make test-jj
make test-ui
make test-slow

# MyGo UI lifetime static checks
go tool mygo vet .

# Vet + test + build
make check
```

UI tests run headlessly via `ui.NewTester`; real `jj` integration tests create isolated temp repos. If parallel slow tests hit local load contention, rerun the specific failing test rather than serializing the entire suite.

---

<p align="center">
  Built with <a href="https://github.com/egoist/mygo">MyGo</a>,
  <a href="https://lucide.dev">Lucide</a>,
  <a href="https://jj-vcs.github.io/jj/">Jujutsu</a> and Go.
</p>
