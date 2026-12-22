# cobra-explorer

[![Go Reference](https://pkg.go.dev/badge/github.com/oakwood-commons/cobra-explorer/explore.svg)](https://pkg.go.dev/github.com/oakwood-commons/cobra-explorer/explore)
[![CI](https://github.com/oakwood-commons/cobra-explorer/actions/workflows/ci.yaml/badge.svg)](https://github.com/oakwood-commons/cobra-explorer/actions/workflows/ci.yaml)

An interactive TUI for any [Cobra](https://github.com/spf13/cobra)-based CLI application. Browse the full command tree, inspect flags and documentation, and build commands visually — all without memorizing help output.

<p align="center">
  <img src="doc/demo.gif" alt="cobra-explorer demo" width="700">
</p>

## Features

- **Command tree navigation** — Browse all commands and subcommands (including deprecated commands with strikethrough and notices) in an interactive tree with `/` fuzzy search
- **Flag discovery** — See all flags with types, defaults (dimmed until overridden), required (`*`) and inherited badges, flag-group rules, descriptions, `/` fuzzy search, and quick `i` (local-only) / `r` (required-only) filters
- **Command builder** — Assemble commands visually with type-aware, validated flag inputs (using each flag's shorthand form when available), positional argument inputs (`cmd.Use` placeholders, `ValidArgs`, and `cmd.Args` validation), live flag-group validation, and per-command session draft retention across tree navigation
- **Clipboard copy** — Copy the assembled command string to your clipboard (native OS clipboard plus OSC 52 fallback for SSH/tmux/headless terminals, with honest copy status feedback and a clickable `[Copy]` pill)
- **Mouse support** — Click panels, commands, bool checkboxes, flag rows, header badges (`theme:` / `?: help`), and `[Copy]`; click-and-drag to highlight and auto-copy text inside any panel or the Help modal; scroll any hovered panel or modal with the mouse wheel
- **Zero-config integration** — Add to any Cobra CLI with a single line of code

## Installation

```bash
go get github.com/oakwood-commons/cobra-explorer
```

Requires Go 1.27.5 or later.

## Quick Start

### Add as a subcommand (recommended)

```go
package main

import (
    "github.com/spf13/cobra"
    "github.com/oakwood-commons/cobra-explorer/explore"
)

func main() {
    rootCmd := buildYourCLI()
    rootCmd.AddCommand(explore.NewCommand(rootCmd))
    rootCmd.Execute()
}
```

Then run:

```bash
mycli explore
```

### Direct launch

```go
import "github.com/oakwood-commons/cobra-explorer/explore"

func main() {
    rootCmd := buildYourCLI()
    if err := explore.Run(rootCmd); err != nil {
        os.Exit(1)
    }
}
```

### Shell Integration (Paste to Prompt)

The TUI renders to `stderr` so `stdout` carries only the built command string when you press `Enter` in the command bar. Wrap the subcommand in a shell function to inject the built command directly onto your prompt:

```bash
# zsh (~/.zshrc)
explore() {
    local cmd
    cmd=$("$@" explore) && [[ -n "$cmd" ]] && print -z "$cmd"
}
# Usage: explore mycli
```

```bash
# bash (~/.bashrc) - bind Ctrl+G to launch explorer for mycli
_mycli_explore() {
    local cmd
    cmd=$(mycli explore) || return
    [[ -n "$cmd" ]] && READLINE_LINE="$cmd" && READLINE_POINT=${#READLINE_LINE}
}
bind -x '"\C-g": _mycli_explore'
```

```fish
# fish (~/.config/fish/config.fish)
function explore
    set -l cmd ($argv explore)
    and test -n "$cmd"
    and commandline -r -- "$cmd"
end
```

## Try the Demo

The repository ships with a runnable demo CLI under [`examples/basic`](examples/basic/main.go) that wires the explorer into a small Cobra command tree (with `run`, `config`, and `version` commands).

Run it directly:

```bash
# From the repository root
go run ./examples/basic explore
```

Or build a binary first:

```bash
# Build the demo into ./bin/demo
go build -o bin/demo ./examples/basic

# Launch the interactive explorer
./bin/demo explore

# Or inspect the plain Cobra CLI it exposes
./bin/demo --help
./bin/demo run server --port 8080
```

If you use [scafctl](https://github.com/oakwood-commons/scafctl), you can also build the demo binary via [`actions.yaml`](actions.yaml):

```bash
scafctl run action build-example
./dist/demo explore
```

Inside the TUI, use the [key bindings](#key-bindings) below to browse the command tree, edit flags, and build a command.

## Configuration

Use functional options to customize behavior:

```go
explore.NewCommand(rootCmd,
    explore.WithBinaryName("mycli"),       // override display name
    explore.WithShowHidden(true),          // show hidden commands
    explore.WithThemeName("dracula"),      // select a theme preset by name
    explore.WithLightTheme(),              // shorthand for WithThemeName("light")
)
```

### Available Options

| Option | Description | Default |
|--------|-------------|---------|
| `WithBinaryName(name)` | Override the binary name shown in the TUI and emitted in built commands | Root command name |
| `WithThemeName(name)` | Select a theme preset by name (unknown names fall back to the default) | Auto (`"light"` on light terminals, else `"dark"`) |
| `WithLightTheme()` | Use the built-in light theme (shorthand for `WithThemeName("light")`) | — |
| `WithShowHidden(bool)` | Show hidden commands in the tree | `false` |

### Themes

The explorer ships with several theme presets, selectable by name via
`WithThemeName`:

| Name | Description |
|------|-------------|
| `dark` | Default dark theme |
| `night` | Darker dark theme with a near-black background |
| `light` | Light theme with a white background |
| `dracula` | Based on the Dracula color scheme |
| `nord` | Based on the Nord color scheme |
| `terminal` | Transparent theme that inherits your terminal's background (light text, for dark terminals) |
| `terminal-light` | Transparent theme for light terminals (dark text) |

See [doc/themes/README.md](doc/themes/README.md) for a screenshot of each theme.

#### Choosing a theme at runtime (`--theme`)

The `explore` command also exposes a `--theme` flag so end users can pick a
theme without any code changes:

```bash
mycli explore --theme dracula
```

Whatever theme the developer configures with `WithThemeName` (or
`WithLightTheme`) acts as the **default** (when neither is configured, the
explorer detects terminal background luminance automatically and switches to
`light` on light terminals, defaulting to `dark`). When a user passes
`--theme`, their choice **overrides** that default for the session; if they omit
the flag, the developer's configured theme (or auto-detected default) is used.
Users can also press `t` inside the TUI to open an interactive theme picker
popup with live preview across all registered presets. Passing an unknown theme
name returns an error listing the valid names, and shell completion suggests
the available presets.

To see the available themes, use the `--list-themes` flag:

```bash
mycli explore --list-themes
```

This prints the list of theme names and exits without launching the TUI.

Each theme is derived from a small `Palette` of semantic colors (background,
foreground, accent, borders, status colors, …), so every panel shares a
consistent surface and text color.

**Contributing a theme:** add a `Palette` to `internal/theme` and register it in
`internal/theme/registry.go` so it becomes selectable by name. Because a preset
is just a palette, adding one is a few lines — see the existing `DarkPalette`
and `LightPalette` for reference.

## Key Bindings

The UI has four focus zones (tree, description, flags, command bar) and adapts to narrow terminals down to `30x11` (smaller terminals show a resize notice instead of overflowing borders). Press `Tab` /
`Shift+Tab` to move between the zones that are available for the selected command;
only the focused zone responds to arrow keys and `Enter`.

| Key | Context | Action |
|-----|---------|--------|
| `Tab` / `Shift+Tab` | Global | Cycle focus forward / backward between zones |
| `t` | Global | Open the interactive color theme picker popup (live preview on `↑`/`↓`, `Enter` to select, `Esc`/`t`/`q` to cancel) |
| `?` | Global | Open / close the keyboard shortcuts help overlay |
| `↑`/`k`, `↓`/`j`, `u`/`d`, `g`/`G` | Help modal | Scroll help content (`?`/`Esc`/`Enter`/`q` closes help) |
| `Ctrl+C` | Global | Quit without emitting a command (also while editing a flag or viewing a modal) |
| `q` | Global | Quit (typed into the field while editing/searching; closes the help/theme modal when open) |
| `↑`/`k`, `↓`/`j` | Tree | Move between commands |
| `→`/`l` | Tree | Expand and descend into subcommands |
| `←`/`h` | Tree | Collapse, or go to parent if already collapsed |
| `Enter` | Tree | Select a runnable command (or expand a group) |
| `Home` / `End` | Tree | Jump to first / last command |
| `/` | Tree | Fuzzy-search commands by name, path, alias, or short description (`Enter` applies search, `Esc` cancels/clears) |
| `Esc` | Tree (filtered) | Clear the active command search |
| `↑`/`k`, `↓`/`j` | Description | Scroll the description text |
| `↑`/`k`, `↓`/`j` | Flags / Args | Move between positional arguments and flags |
| `/` | Flags / Args | Fuzzy-search arguments and flags by name, shorthand, or usage (`Enter` applies search, `Esc` cancels/clears) |
| `i` | Flags / Args | Toggle inherited (global) flags on or off (persists across commands) |
| `r` | Flags / Args | Toggle required-only (`*`) inputs (resets on command switch) |
| `Esc` | Flags / Args (filtered) | Clear active flag search first, then active `i`/`r` filters |
| `PgUp`/`Ctrl+U`, `PgDn`/`Ctrl+D` | Flags / Args | Scroll long flag or argument details |
| `Space` | Flag (bool) | Toggle the flag |
| `+` / `-` | Flag (count) | Increment / decrement a count flag directly |
| `Enter` | Flags / Args | Toggle a bool, or start editing an argument or value flag |
| `Alt+←`/`Alt+→`, `Ctrl+W`, `Ctrl+U` | Flag / Arg (editing) | Word navigation, delete previous word, clear before cursor (bracketed paste also supported) |
| `→` (at end) / `↑`/`↓` | Flag (editing) | Accept / cycle async completion suggestions |
| `Alt+Enter` / `Ctrl+N` | Flag (`stringArray`, editing) | Commit current item and add another (commas stay literal) |
| `Backspace` / `Delete` | Flag (choice, editing) | Clear the selected enum value |
| `Enter` / `Tab` | Flag / Arg (editing) | Validate and commit the value (invalid typed values stay in edit mode with an inline error) |
| `Esc` | Flag / Arg (editing) | Cancel and restore the previous value |
| `Enter` | Command Bar | Paste the command to the shell |
| `c` | Command Bar | Copy the command string to the clipboard |
| `←`/`h`, `→`/`l` | Command Bar | Scroll a long command horizontally |
| `Home`/`0`, `End`/`$` | Command Bar | Jump to the start / end of the command |

**Mouse:** Click any panel to focus it, click commands to select or expand/collapse, click boolean flags to toggle immediately (click other flags/args to focus and click again to edit), click `[Copy]` in the Command Bar or `theme:` / `?: help` in the header bar, click-and-drag inside any panel (or the `?` Help modal) to highlight and auto-copy text without grabbing panel borders, and use the scroll wheel over any panel, Command Bar, or open modal. Hold `Shift` (or `Option` on macOS Terminal/iTerm2) while dragging if you want native terminal text selection instead.

## Architecture

```mermaid
graph TD
    A[Cobra Command Tree] -->|introspection| B[Tree Model]
    B --> C[TUI Application - Bubble Tea]
    C --> D[Tree Navigator Panel]
    C --> E[Detail Panel]
    C --> F[Command Builder Panel]
    F -->|Enter| G[Shell Command Line]
    F -->|c| H[Clipboard Copy]
```

The library introspects your Cobra command tree at startup (read-only, never mutates) and presents it through a [Bubble Tea](https://github.com/charmbracelet/bubbletea) TUI with multiple interactive panels.

## Development

Repository tasks are defined in [`actions.yaml`](actions.yaml) and executed with [scafctl](https://github.com/oakwood-commons/scafctl):

```bash
# Run tests with race detection
scafctl run action test

# Run linter
scafctl run action lint

# Build the demo CLI into dist/demo
scafctl run action build-example

# Run all CI checks locally (format-check, lint, test, build)
scafctl run action ci

# Validate actions.yaml
scafctl validate -f actions.yaml
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for development guidelines.

## License

Apache License 2.0 — see [LICENSE](LICENSE) for details.
