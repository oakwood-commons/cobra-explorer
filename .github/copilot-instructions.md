# Copilot Instructions for cobra-explorer

<!-- copilot-review:start -->
For pull request code review, follow the review contract in [`REVIEW.md`](../REVIEW.md) at the repo root. It is the single source of truth; do not duplicate it here.
<!-- copilot-review:end -->

## Git and Release Policy (read first)

**The agent must never write to git history or publish releases. Committing, tagging, and releasing are human-only actions, always performed manually by a person.**

- NEVER run `git commit` (including `git commit --amend`), `git merge`, `git rebase`, `git reset`, `git revert`, `git cherry-pick`, or any command that creates or rewrites commits.
- NEVER run `git push` or otherwise publish changes to a remote.
- NEVER create, move, or delete git tags (`git tag`), and never cut, draft, or publish a release.
- Allowed git actions are limited to read-only inspection (`git status`, `git diff`, `git log`, `git show`) and staging (`git add`).
- When work is ready to be committed, tagged, or released, STOP and hand the user a ready-to-run command (with DCO sign-off `-s` where applicable) for them to run themselves.
- This applies to every workflow. The release flow in `.github/prompts/prepare-release.prompt.md` follows the same rule.

## Project Overview

cobra-explorer is a Go library that provides an interactive TUI (Terminal User Interface) for any Cobra-based CLI application. It allows users to visually browse command trees, inspect flags, and build commands interactively.

## Architecture

### Public API (`explore/`)

The public API surface is intentionally minimal and lives in `explore/`:

- `explore/explore.go` — `Run()` and `NewCommand()` entry points
- `explore/options.go` — Functional options (`WithBinaryName`, `WithThemeName`, `WithShowHidden`, `WithLightTheme`)
- `explore/doc.go` — Package-level documentation

Import path: `github.com/oakwood-commons/cobra-explorer/explore`

**Rule:** Never add new exported symbols to `explore/` without explicit discussion. The public API should stay minimal.

### Internal Packages (`internal/`)

All implementation lives under `internal/` to prevent consumers from depending on implementation details:

| Package | Responsibility |
|---------|---------------|
| `internal/model` | Root Bubble Tea model (Init, Update, View), focus management |
| `internal/tree` | Command tree data structure, Cobra introspection, navigation |
| `internal/builder` | BuiltCommand type, command string serialization |
| `internal/flaginput` | Type-aware flag input widgets (text, toggle, choice, slice, stepper) |
| `internal/clipboard` | OS-specific clipboard support (build tags) |
| `internal/theme` | Theme struct and built-in themes (dark/light) |
| `internal/layout` | Panel sizing and responsive layout calculations |
| `internal/scrollbar` | Custom scrollbar rendering component |
| `internal/search` | Case-insensitive fuzzy / substring matcher and inline search bar |

### Design Document

The `design/` directory contains the initial design spec:
- `initial-design-document.md` — The original architecture, package layout, key types, focus zones, key bindings, flag inputs, and execution model. This is a historical snapshot of the initial design and is **not** kept in sync with ongoing changes, so it may diverge from current behavior.

**Consult the initial design document** for architectural background and intent, but treat the code and `README.md` as the source of truth for current behavior.

## Coding Conventions

### Go Style

- Follow standard Go conventions (`gofmt`, `go vet`)
- Use `golangci-lint` with the project's `.golangci.yaml` configuration
- Prefer returning errors over panicking
- Use `fmt.Errorf("cobra-explorer: %w", err)` for error wrapping

### Bubble Tea Patterns

- Every TUI component follows the Elm architecture: Model struct + `Init()`, `Update(msg)`, `View()` methods
- Components communicate via typed messages (`tea.Msg` implementations) — never share mutable state
- Use `tea.Cmd` for async operations, never use goroutines directly in Update
- Keep `View()` functions pure — they should only read model state and return a string
- Handle `tea.WindowSizeMsg` in every component that does layout

### Cobra Integration

- The library NEVER mutates the Cobra command tree — it's read-only introspection
- Use `cmd.Commands()` to get subcommands, `cmd.LocalFlags()` and `cmd.InheritedFlags()` for flags
- Required flag detection uses `f.Annotations[cobra.BashCompOneRequiredFlag]`
- The "explore" command itself is excluded from the tree to avoid recursion

### Lipgloss / Styling

- All styles are defined in `internal/theme/theme.go` — never use inline `lipgloss.NewStyle()` in View functions
- Use `lipgloss.Place()` for positioning, but always truncate output to panel height after calling it (it pads but doesn't truncate)
- Panel dimensions: `lipgloss.Style.Width(w).Height(h)` sets INNER content dimensions; total size includes borders

### Testing

- Test model state, not View() string output (too brittle)
- Use table-driven tests for input handling across flag types
- Test tree building with Cobra command fixtures
- Platform-specific clipboard code uses build tags — test with mocks

### File Organization

- New TUI components go in their own package under `internal/`
- Messages shared between components belong in the component that sends them
- Keep the root package files minimal — route to internal packages immediately

### Documentation Sync

- Whenever a change alters how the application is interacted with or how it behaves (key bindings, flag input behavior, panel navigation, options, visible output, etc.), check the change against `README.md`.
- If the observable behavior described in `README.md` no longer matches, update `README.md` in the same change so the docs stay accurate.
- This applies to behavior changes even when not explicitly asked to update docs — treat the doc update as part of completing the behavior change.

## Build & Test Commands

Repository tasks live in root [`actions.yaml`](../actions.yaml) (see [`AGENTS.md`](../AGENTS.md) for the full command list and invariants):

~~~bash
scafctl run action build         # Compile all packages (go build ./...)
scafctl run action test          # Run tests with -race and -shuffle=on
scafctl run action test-cover    # Run tests with atomic coverage into cover/cover.out
scafctl run action format-check  # Verify gofmt -s formatting
scafctl run action lint          # Run golangci-lint
scafctl run action lint-fix      # Run golangci-lint with auto-fix
scafctl run action bench         # Run Go benchmarks
scafctl run action clean         # Remove build and coverage artifacts
scafctl run action ci            # Full local CI pipeline
~~~

## Common Tasks

### Adding a new functional option

1. Add the field to `config` struct in `explore/options.go`
2. Create `With<Name>` function returning `Option`
3. Handle the new config field in `explore/explore.go` when building `model.Options`
4. Update README.md options table

### Adding a new flag input type

1. Implement the `FlagInput` interface in `internal/flaginput/`
2. Add the type detection logic in `flaginput.go` dispatcher
3. Add tests with representative flag definitions

### Adding a new panel/component

1. Create a new package under `internal/`
2. Implement `Init()`, `Update()`, `View()` methods
3. Define message types for communication with parent model
4. Integrate in `internal/model/model.go`'s Update and View

## Dependencies

- `charm.land/bubbletea/v2` — TUI framework
- `charm.land/bubbles/v2` — Reusable TUI components
- `charm.land/lipgloss/v2` — Terminal styling
- `github.com/spf13/cobra` — The CLI framework being explored (peer dependency)
- `github.com/spf13/pflag` — Flag handling (transitive via Cobra)

Keep the dependency footprint minimal. Only add new dependencies from the Charm ecosystem (`charm.land/*`) unless there's a strong reason otherwise.
