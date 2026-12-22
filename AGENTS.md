# AGENTS.md

Agent guide for `oakwood-commons/cobra-explorer`, a Go library providing an interactive Bubble Tea TUI for browsing, inspecting, and building commands in any Cobra-based CLI application.

## Commands

Repository tasks live in root `actions.yaml`. Run them with `scafctl run action <name>`:

~~~bash
scafctl run action build          # Compile all packages in the module (go build ./...)
scafctl run action build-example  # Build interactive demo binary into dist/demo(.exe)
scafctl run action test           # Run unit tests with -race and -shuffle=on
scafctl run action test-cover     # Run tests with atomic coverage into cover/cover.out
scafctl run action cover-html     # Render HTML coverage report into cover/coverage.html
scafctl run action format-check   # Fail if any Go file needs gofmt -s
scafctl run action fmt            # Format Go source files in place with gofmt -s
scafctl run action vet            # Run go vet ./...
scafctl run action lint           # Run golangci-lint run ./...
scafctl run action lint-fix       # Run golangci-lint run --fix ./...
scafctl run action bench          # Run benchmarks with memory allocation stats
scafctl run action mod-tidy       # Run go mod tidy
scafctl run action mod-verify     # Run go mod verify
scafctl run action clean          # Remove dist/, cover/, coverage.out, coverage.html
scafctl run action ci             # Full local gate: format-check, lint, test, build
~~~

Validate `actions.yaml` after editing it:

~~~bash
scafctl validate -f actions.yaml
~~~

To launch the interactive demo CLI in your terminal:

~~~bash
go run ./examples/basic explore
~~~

## Package Layout

- `explore/`: Minimal public API (`Run`, `NewCommand`, and functional options `WithBinaryName`, `WithThemeName`, `WithLightTheme`, `WithShowHidden`).
- `internal/model/`: Root Bubble Tea model (`Init`, `Update`, `View`), focus zones, modals, and mouse/keyboard routing.
- `internal/tree/`: Cobra command-tree read-only introspection, node structure, navigation, and tree filtering.
- `internal/builder/`: `BuiltCommand` state and shell-safe command string serialization.
- `internal/flaginput/`: Type-aware flag and positional argument input widgets (`text`, `toggle`, `choice`, `slice`, `stepper`).
- `internal/clipboard/`: OS-specific clipboard integration (with build tags) and OSC 52 fallback.
- `internal/theme/`: Semantic `Palette` definitions, precomputed `Theme` styles, and preset registry (`dark`, `night`, `light`, `dracula`, `nord`, `terminal`, `terminal-light`).
- `internal/layout/`: Responsive panel dimension and layout calculations.
- `internal/scrollbar/`: Custom scrollbar rendering component.
- `internal/search/`: Case-insensitive fuzzy/substring matcher and inline search bar.
- `examples/basic/`: Runnable Cobra demo CLI embedding `explore.NewCommand`.
- `doc/`: Demo VHS tape/GIF and per-theme screenshots.
- `design/`: Historical initial design document (verify current behavior against code and `README.md`).
- `actions.yaml`: Root scafctl Solution defining local and CI tasks.
- `.github/workflows/ci.yaml`: Calls `oakwood-commons/.github/.github/workflows/go-ci.yml@v1` (`CI / DCO`, `CI / Lint`, `CI / Test`).

## Key Invariants

- **Minimal public API**: Never add new exported symbols to `explore/` without explicit justification; keep implementation packages under `internal/`.
- **Read-only Cobra introspection**: Never mutate the caller's `*cobra.Command` tree or `pflag.FlagSet` state, and always exclude the `"explore"` command itself from the tree to prevent recursion.
- **Bubble Tea & Lipgloss discipline**: Keep `View()` functions pure and side-effect-free, source all styles from `internal/theme` (never call `lipgloss.NewStyle()` inline in `View()`), truncate output after `lipgloss.Place()`, run async side effects via `tea.Cmd` (never spawn raw goroutines inside `Update()`), and render TUI output to `stderr` so `stdout` carries only the emitted command string.
- **Formatting, lint, and vulnerability hygiene**: Keep all Go code `gofmt -s` clean, pass `golangci-lint` (`.golangci.yaml`), `go mod tidy` with zero diff, and `govulncheck ./...` with zero reachable vulnerabilities.
- **Testing & documentation sync**: Write table-driven tests using `testify` asserting model state transitions rather than brittle `View()` string snapshots, keep tests `-race`-clean with 70%+ coverage on new or changed code, and update `README.md` whenever user-observable behavior, key bindings, themes, or options change.

## Commits and PRs

- Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/).
- Every non-merge branch commit must include both DCO sign-off (`-s`) and a cryptographic signature (`-S`): `git commit -s -S` (verified by `CI / DCO` and branch protection; GitHub's synthetic `refs/pull/<N>/merge` ref is an unsigned test-merge commit).
- Keep all code, comments, docs, and examples strictly public open-source content.
- Required pull request checks are `CI / DCO`, `CI / Lint`, and `CI / Test`.
- Follow `REVIEW.md` for code review criteria.
