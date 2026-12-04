# AGENTS.md

Cove is a lightweight, pure-Go desktop workspace for running and reviewing multiple AI coding agents in parallel across isolated Git worktrees. It is built on [MyGo](https://github.com/egoist/mygo)'s GPU-rendered native UI (`package ui`) with zero WebView and zero CGO.

**Read [DESIGN.md](DESIGN.md) before modifying or adding any UI.** It defines Cove's color tokens, typography, spacing, component contracts, and visual guardrails.

## Hard Rules

- **Pure Go, `CGO_ENABLED=0` always.** Never introduce `import "C"` or CGO-dependent libraries (such as `git2go` or CGO SQLite). Shell out to system `git` / `gh` via `os/exec` and use MyGo's purego `plugins/terminal` (`libghostty-vt`) for embedded terminals.
- **Native UI only.** Do not add WebView pages, HTML/JS frontends, Node, or Bun runtime dependencies. All UI is written in Go using `github.com/egoist/mygo/ui`, `ui/editor`, `ui/markdown`, and `plugins/terminal`.
- **Strict package boundary.** `internal/components` is Cove's reusable, domain-agnostic native UI kit. It must never import `internal/ui` or reference Cove domain types (`Repo`, `Thread`, `ChatTab`). Dependency flow is strictly unidirectional:
  `main` -> `internal/ui` -> (`internal/components`, `internal/agent`, `internal/git`, `internal/config`, `internal/i18n`) -> `github.com/egoist/mygo/ui`.
- **Unique keys everywhere.** Every dynamic list item, tab, split pane, menu item, and per-tab input must use a stable, unique `c.Key(...)`. Remember that two split panes can render simultaneously; scope per-pane and per-tab widget keys with `pane.ID` / `tab.ID`. `ui.NewTester` panics on duplicate keys under the same parent.
- **Never block the UI frame.** Run `git`, `gh`, CLI agent streams, and local hook servers on background goroutines, then apply state mutations on the UI thread via `app.Win.Update(func() { ... })`.
- **Keep headless tests deterministic and isolated.** Never spawn real PTY shells or hit the network in unit tests. Tests must call `app.DisableLiveTerminal()` and use synthetic fixtures only.
- **Keep translations in sync.** All user-facing UI strings belong in `internal/i18n/locales/en.json` and `internal/i18n/locales/zh-Hans.json` (verified by `TestCatalogKeyParity`). Never hardcode new UI copy in views.

## Architecture & Directory Map

```text
cove/
├── main.go                       # Desktop window bootstrap, native app menu, shutdown cleanup
├── go.mod                        # Pure-Go module depending on github.com/egoist/mygo
├── DESIGN.md                     # Visual design system specification (getdesign.md format)
├── AGENTS.md                     # Engineering rules and repository guide for coding agents
└── internal/
    ├── agent/                    # Local CLI streaming runners (claude, codex, agy), PATH detection, loopback Hook server
    │   ├── types.go              # Provider, PermissionMode, Event, RunRequest, RunHandle, DetectCLIs, ExecRunner
    │   ├── claude.go             # Claude Code CLI args & stream-json parser (--output-format stream-json, --resume)
    │   ├── codex.go              # OpenAI Codex CLI args & JSONL parser (codex exec --json, exec resume)
    │   ├── antigravity.go        # Antigravity CLI args & stream-json parser (agy -p --output-format stream-json)
    │   ├── hook.go               # Loopback HTTP Hook server (PreToolUse blocking approval, Notification, Stop)
    │   ├── proc_unix.go          # Process-group isolation (Setpgid) and full subtree termination on cancel
    │   └── agent_test.go         # Synthetic stream parser, Hook server, and subprocess cancellation unit tests
    ├── git/                      # Pure-Go wrappers around system git & gh CLIs
    │   ├── git.go                # InspectRepo, CreateWorktree, RemoveWorktree, StatusAndDiffs, CommitAndPush, CreatePR, OpenInEditor
    │   └── git_test.go           # Synthetic temp-repo worktree lifecycle and diff unit tests
    ├── components/               # Reusable, domain-agnostic native UI components (see DESIGN.md)
    │   ├── theme.go              # Palette (Light/Dark OKLCH), Radius/MonoFont tokens, UITheme
    │   ├── button.go             # PrimaryButton, PrimaryKeycapButton, SecondaryButton, GhostButton, IconButton
    │   ├── surface.go            # Card, Inset, ComposerSurface, Divider
    │   ├── controls.go           # Segmented, Switch, NavItem, SettingRow, StatusPill, Badge, Keycap, RemovableChip, SearchInput, TextField
    │   ├── menu.go               # ClampPosition, MenuBackdrop, MenuCard, MenuItem, MenuSubmenuTrigger, MenuDivider, ColorSwatches
    │   ├── modal.go              # Centered modal dialog container
    │   └── components_test.go    # Headless unit tests for generic components
    ├── config/                   # Atomic local JSON preferences (onboarding, locale, enabled agents)
    │   ├── prefs.go
    │   └── prefs_test.go
    ├── i18n/                     # Embedded ARB/ICU message catalogs wired into MyGo's CLDR i18n
    │   ├── i18n.go               # Catalog registration, Normalize, T, Tf, NextLocale, ShortLabel
    │   ├── i18n_test.go          # Key-parity and ICU formatting unit tests
    │   └── locales/
    │       ├── en.json           # Source English catalog
    │       └── zh-Hans.json      # Simplified Chinese catalog
    └── ui/                       # Cove workspace views & state (package coveui)
        ├── app.go                # Root App state, global shortcuts, nested ui.Split layout, actions
        ├── runtime.go            # Live agent streaming, real Git worktree/diff/PR wiring, native repo picker, Hook callbacks
        ├── model.go              # Domain models (Repo, Thread, Message, DiffFile, ApprovalCard) & seed data
        ├── tabs.go               # Multi-tab & 4-way split pane state (ChatTab, ChatPane, pin/color/rename/move)
        ├── sidebar.go            # Left repo/worktree sidebar, search, status filter, hook trigger
        ├── chat.go               # Chat-first pane: tab bar, subheader, inline Agent blocks, libghostty-vt tray, composer
        ├── diffpanel.go          # Right collapsible Changes inspector (Unified/Split editor.DiffView)
        ├── contextmenu.go        # Floating tab right-click menu, 4-way split submenu, rename modal
        ├── onboarding.go         # First-launch 2-step language & agent selection wizard
        ├── settings.go           # Settings page (General, Appearance, Agents, Worktrees, Notifications)
        ├── icons.go              # Pre-parsed inline SVG icon set
        └── app_test.go           # Headless ui.NewTester interaction & Light/Dark render tests
```

## Workspace Shortcuts

Keep global keyboard shortcuts aligned across `internal/ui/app.go` and `main.go`:

| Shortcut | Action |
| :--- | :--- |
| `CmdOrCtrl+T` / `CmdOrCtrl+N` | Open a new blank worktree chat tab in the focused pane |
| `CmdOrCtrl+W` | Close the active tab in the focused pane |
| `CmdOrCtrl+R` | Rename the active tab (`更改标题`) |
| `CmdOrCtrl+\` | Toggle side-by-side split chat panes |
| `CmdOrCtrl+D` | Toggle the right Changes & Diff inspector |
| `CmdOrCtrl+,` | Open or close the Settings page |
| `Ctrl+\`` | Toggle the slide-up `libghostty-vt` terminal tray |
| `Enter` | Submit the active chat composer or new-worktree prompt |
| `CmdOrCtrl+Enter` | Insert a newline in the active chat composer or new-worktree prompt |
| `Escape` | Dismiss open context menus or modals |

## Commands

Run all commands from the repository root:

```sh
# Launch the native desktop app
CGO_ENABLED=0 go run .

# Compile and static-check all packages
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go vet ./...

# Run all headless UI and component unit tests
CGO_ENABLED=0 go test -v ./...

# Render Light/Dark workspace, split-pane, and context-menu PNG snapshots for visual review
COVE_SCREENSHOT_DIR=/tmp/cove-shots CGO_ENABLED=0 go test -v ./internal/ui
```

## Development & Verification Checklist

1. **Reusable UI first:** Before styling a new control inline in `internal/ui`, check `internal/components` and add a reusable primitive there if it is domain-agnostic.
2. **Test behavior changes with `ui.NewTester`:** Exercise clicks, right-clicks (`tester.RightClick`), tab/pane transitions, and both Light (`ThemeMode = 1`) and Dark (`ThemeMode = 2`) themes.
3. **Avoid brittle wall-clock waits:** Never sleep in tests; assert directly on state after `ui.Tester` input settles.
4. **Verify before finishing:** Always run `CGO_ENABLED=0 go build ./...`, `CGO_ENABLED=0 go vet ./...`, and `CGO_ENABLED=0 go test -v ./...`, and inspect rendered PNG frames whenever changing layout, spacing, overlays, or typography.
