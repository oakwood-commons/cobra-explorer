# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Mouse support (`tea.MouseModeCellMotion`): click panels to focus, click tree
  commands to select or toggle group expansion, single-click boolean flags to
  toggle (click an already-focused non-bool input to edit), click the Command
  Bar `[Copy]` pill or header `theme:` / `?: help` badges, click outside modals
  to dismiss, click-and-drag inside any panel or the Help modal to highlight and
  auto-copy text (clamped cleanly to panel interiors, never copying borders), and
  scroll any hovered panel, Command Bar, or modal with the mouse wheel.
- Auto dark/light theme detection, interactive theme picker popup, and help modal:
  - Automatically queries terminal background luminance (`tea.RequestBackgroundColor`)
    when neither `WithThemeName`/`WithLightTheme` nor `--theme` is specified,
    switching to the built-in `light` theme on light terminals.
  - Press `t` outside text/search inputs to open a centered theme picker modal
    showing all registered presets with live preview while scrolling (`Enter`
    confirms, `Esc`/`t`/`q` cancels and restores the prior theme; active theme
    shown in the header bar and `t: theme` hinted in the footer).
  - Press `?` to open a centered, scrollable keyboard shortcuts help modal
    overlay (`Esc`/`?`/`Enter`/`q` to close).
- Fuzzy search and quick filters: press `/` in the Commands panel to live-filter
  commands by name, path, aliases, or short description (auto-expanding matching
  branches; `Enter` keeps the filter active until `Esc` clears it), and press
  `/`, `i` (hide/show inherited global flags, sticky across commands), or `r`
  (required-only inputs, resets on command switch) in the Flags/Arguments panel.
- Lazy, non-blocking completion suggestions: Cobra `RegisterFlagCompletionFunc`
  callbacks are captured without running at startup and loaded asynchronously
  when editing a flag as inline autocomplete suggestions (`→` to accept, `↑`/`↓`
  to cycle) without locking out free-text entry.
- Per-command session draft retention: entered flag values and positional
  arguments are preserved when navigating away and returning to a command in the
  tree.
- Positional argument inputs and validation: commands that declare placeholders
  in `cmd.Use` (e.g. `set [key] [value]`, `cp <src> <dst>`, `<files...>`),
  static `ValidArgs`, `cobra.ArbitraryArgs`, or a `cmd.Args` validator now
  surface editable argument slots above flags, validate against `cmd.Args` /
  required `<arg>` counts before emitting, and insert `--` automatically when a
  positional argument starts with `-`.

### Changed

- Lower `go.mod` minimum Go version from `1.27.1` to `1.26.0` (matching the
  Bubble Tea v2 dependency floor) and update `README.md` accordingly.
- Theme flag and argument input rows dynamically: precompute `Theme.Whitespace`
  (removing all inline `lipgloss.NewStyle()` calls from `View` paths), size the
  flag/arg label column to the longest name in the command (`16..28` cols),
  mark required flags/arguments with `*`, style active overrides separately from
  dimmed defaults, and theme `bubbles/v2/textinput` colors so editing stays
  legible on light and transparent themes.
- Render the Bubble Tea TUI to `stderr` instead of `stdout` so shell wrappers
  such as `cmd=$(mycli explore)` capture only the built command string without
  ANSI/TUI escape sequences.
- The flags panel no longer swallows global shortcuts: `q` (and every other
  shortcut) now works while the flags panel is focused. Keys are captured by a
  field only after `Enter` starts editing it, and while editing only `Enter` /
  `Tab` (commit), `Esc` (cancel) and `Ctrl+C` (quit) are handled.

### Removed

- Duplicate top-level `doc/themes/terminal.tape` and
  `doc/themes/terminal-light.tape` (canonical per-theme tapes live under
  `doc/themes/tapes/`).
- **Breaking:** in-TUI command execution. The `WithExecution` option and the
  internal `executor` package are gone, along with the full-screen output view.
  `Enter` in the command bar now always hands the built command back to the
  shell. Remove `explore.WithExecution(...)` from your `explore.NewCommand` /
  `explore.Run` calls.

### Fixed

- Run native clipboard writes asynchronously in a `tea.Cmd`, report honest
  copy status (`✓ Copied`, `Sent (OSC 52)`, or `✗ Failed (OSC 52)` with OSC 52
  fallback via Bubble Tea on unavailable or failing native clipboards), clear
  stale copy badges after flag or argument edits, select Linux clipboard helpers
  by active session environment (WSL `win32yank.exe`/`clip.exe` before
  `WAYLAND_DISPLAY` and `DISPLAY`) with 3s timeouts, and add a fallback stub so
  non-Linux/macOS/Windows `GOOS` targets compile cleanly.
- Migrated text and slice flag editing to `bubbles/v2/textinput` (rune-safe
  editing, word motion, and bracketed paste) and replaced byte-sliced truncation
  and horizontal command-bar windowing with display-width/grapheme-safe
  `lipgloss.Width` + `ansi.Truncate`/`ansi.Cut`, fixing UTF-8/emoji/CJK
  corruption.
- Separated `stringArray` flags (preserving literal commas, multi-entry via
  `Alt+Enter`/`Ctrl+N`) from comma-delimited `stringSlice` flags, displayed
  slice default values, and left-clipped older items while editing so the cursor
  stays visible.
- Checked `ValidValues` before primitive type dispatch (allowing typed enums to
  use `Choice`), allowed clearing a `Choice` with `Backspace`/`Delete`, added
  active edit-state styling plus direct `+`/`-` stepping for `count` flags.
- Wired `tree.Model.SetFocused` to the active zone so the focused tree cursor
  style renders, routed flag/argument details through the scrollable viewport
  with `PgUp`/`PgDn` scrolling and scrollbar, and constrained narrow terminals
  cleanly (rendering a "Terminal too small" view below 30x11 instead of
  overflowing borders).
- Validate typed flag inputs (`int*`, `uint*`, and `float*` with exact bit-size
  bounds, plus `duration`) on commit; invalid values keep the field open and
  display an inline error instead of emitting broken commands.
- Enforce required persistent (inherited) flags in `AllFlags()` ordering and
  required-flag validation (`MarkPersistentFlagRequired`).
- Enforce Cobra 1.8+ flag groups (`MarkFlagsRequiredTogether`,
  `MarkFlagsOneRequired`, `MarkFlagsMutuallyExclusive`) in the command bar and
  display peer relationships in flag details.
- Exclude only the explorer command itself (by pointer when created via
  `NewCommand`, or top-level `"explore"` via `Run`) so nested subcommands named
  `explore` remain visible and renamed explorer commands still exclude
  themselves.
- Display accurate command `Usage` lines (including positional argument
  placeholders from `cmd.Use`) and show deprecated commands in the tree with
  strikethrough and their deprecation notice.
- Propagate `WithBinaryName` into the command tree so the tree root, details
  panel, usage text, and assembled command string all use the configured binary
  name.
- Quote built command arguments with POSIX single-quoting so values containing
  shell metacharacters (`$`, `` ` ``, `*`, `;`, `|`, `~`, `!`, quotes,
  newlines, or empty strings) cannot expand or split when pasted into a shell.
- Emit valid `pflag` syntax for `count` flags (`-vvv` / `-v=5` / `--verbose=3`),
  default-`true` `bool` flags toggled off (`-c=false` / `--color=false`), and
  flags with `NoOptDefVal` (`--flag=value`), and distinguish explicit empty
  string values (`SetFlag`) from unset flags (`UnsetFlag`).
- A flag with a long usage string no longer overflows the details panel and
  breaks the layout while the flags panel is focused; the text now wraps to the
  panel width.
- The details panel wraps long description text on word boundaries again instead
  of cutting it off at the panel edge, so the end of a long sentence is no
  longer lost (a regression from the Bubble Tea v2 migration).

## [0.2.0] - 2026-08-05

### Changed

- Migrated to the Bubble Tea v2 ecosystem (`charm.land/bubbletea/v2`,
  `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`). This is an internal
  change with no intended difference in behavior or key bindings.
- Minimum Go version raised to 1.25 (required by `charm.land/bubbles/v2`).

## [0.1.1] - 2026-08-05

### Fixed

- In-process execution now captures output written directly to `os.Stdout` and
  `os.Stderr` by command handlers (e.g. `fmt.Println`), not just output routed
  through Cobra's writer. On Unix, file-descriptor-level redirection also
  captures commands that cache `os.Stdout` before running — most notably
  Cobra's generated `completion` command — which previously produced no output.
- Execution result view now spans the full panel width so the themed background
  covers the entire row.

## [0.1.0] - 2026-07-15

### Added

- Interactive TUI command tree navigator with expand/collapse and keyboard navigation
- Detail panel with command documentation (short, long, usage, aliases, examples, subcommands)
- Flag inspector panel showing per-flag metadata (type, default, required, inherited, valid values)
- Command builder with type-aware flag inputs (text, toggle, choice, slice, stepper)
- In-process command execution via Cobra with a scrollable full-screen output view
- Required-flag validation with a live "missing flags" indicator in the command bar
- Clipboard copy support (macOS, Linux, Windows) via build-tagged implementations
- Responsive multi-panel layout with Tab/Shift+Tab focus zone cycling
- Custom proportional scrollbars for the tree, detail, and flags panels
- Theme preset registry (`internal/theme`) with `Register`, `Get`, and `Names`,
  letting contributors add selectable themes from a small color `Palette`
- Built-in theme presets: `dark`, `night`, `light`, `dracula`, `nord`,
  `terminal`, and `terminal-light`
- `night` theme preset — a darker variant of the dark theme with a near-black
  background for low-light environments and OLED displays
- `terminal` and `terminal-light` theme presets — transparent themes that
  inherit the host terminal's background (tuned with light and dark text for
  dark and light terminals respectively)
- Theme showcase in `doc/themes/` with a screenshot of every built-in theme,
  plus a VHS tape (`doc/themes/themes.tape`) to regenerate them
- `Run()` for direct TUI launch
- `NewCommand()` for embedding as a Cobra subcommand
- Functional options: `WithBinaryName`, `WithLightTheme`, `WithShowHidden`,
  `WithExecution`, and `WithThemeName`
- Comprehensive test suite across all packages (builder, clipboard, executor, flaginput, layout, model, scrollbar, theme, tree, and the public `explore` API)

[Unreleased]: https://github.com/oakwood-commons/cobra-explorer/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/oakwood-commons/cobra-explorer/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/oakwood-commons/cobra-explorer/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/oakwood-commons/cobra-explorer/releases/tag/v0.1.0
