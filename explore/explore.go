package explore

import (
	"fmt"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/oakwood-commons/cobra-explorer/internal/model"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
)

// defaultTUIOutput is where the interactive TUI renders so that stdout remains
// clean for emitting the assembled command string to a calling shell wrapper.
var defaultTUIOutput io.Writer = os.Stderr

// Run launches the interactive TUI explorer for the given cobra root command.
// The TUI renders to stderr so that when the user selects a command and presses
// Enter, only the built command string is printed to stdout. A calling shell
// wrapper can capture stdout and place it in the readline buffer.
func Run(root *cobra.Command, opts ...Option) error {
	return run(root, os.Stdout, defaultTUIOutput, nil, opts...)
}

func newModel(root *cobra.Command, opts ...Option) model.Model {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(&cfg)
	}

	th, themeSet := theme.Default(), false
	if cfg.themeName != "" {
		if t, ok := theme.Get(cfg.themeName); ok {
			th, themeSet = t, true
		}
	}

	return model.New(root, model.Options{
		BinaryName: cfg.binaryName,
		Theme:      th,
		ThemeSet:   themeSet,
		ShowHidden: cfg.showHidden,
		ExcludeCmd: cfg.excludeCmd,
	})
}

func run(root *cobra.Command, stdout, tuiOut io.Writer, extraProgOpts []tea.ProgramOption, opts ...Option) error {
	m := newModel(root, opts...)

	// Render the TUI to stderr (tuiOut) so stdout carries only the built
	// command string. AltScreen is requested declaratively by the model's
	// View(); NewProgram no longer takes a WithAltScreen option in bubbletea v2.
	progOpts := make([]tea.ProgramOption, 0, 1+len(extraProgOpts))
	progOpts = append(progOpts, tea.WithOutput(tuiOut))
	progOpts = append(progOpts, extraProgOpts...)
	p := tea.NewProgram(m, progOpts...)
	finalModel, err := p.Run()
	if err != nil {
		return err
	}

	// Check if user exited with a command to emit
	if msg, ok := finalModel.(exitCommander); ok {
		if cmd := msg.ExitCommand(); cmd != "" {
			fmt.Fprintln(stdout, cmd)
		}
	}

	return nil
}

// exitCommander is implemented by the model to retrieve the exit command.
type exitCommander interface {
	ExitCommand() string
}

// NewCommand creates a *cobra.Command that launches the explorer when run.
// Embed this as a subcommand of your CLI's root command:
//
//	rootCmd.AddCommand(explore.NewCommand(rootCmd))
//
// The command exposes a --theme flag so end users can pick a theme preset at
// runtime. Any theme the developer configured via WithThemeName acts as the
// default; when the user passes --theme, their choice overrides it.
func NewCommand(root *cobra.Command, opts ...Option) *cobra.Command {
	var (
		themeName  string
		listThemes bool
	)

	cmd := &cobra.Command{
		Use:   "explore",
		Short: "Interactively explore available commands",
		Long:  "Launch an interactive TUI to browse commands, view documentation, and build commands.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if listThemes {
				fmt.Fprintln(cmd.OutOrStdout(), "Available themes:")
				for _, name := range theme.Names() {
					fmt.Fprintf(cmd.OutOrStdout(), "  %s\n", name)
				}
				return nil
			}
			runOpts, err := buildCommandRunOpts(cmd, opts, themeName)
			if err != nil {
				return err
			}
			return run(root, cmd.OutOrStdout(), cmd.ErrOrStderr(), nil, runOpts...)
		},
	}

	cmd.Flags().StringVar(&themeName, "theme", "",
		"color theme to use (see --list-themes for available names)")
	cmd.Flags().BoolVar(&listThemes, "list-themes", false,
		"list the available color themes and exit")
	_ = cmd.RegisterFlagCompletionFunc("theme",
		func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return theme.Names(), cobra.ShellCompDirectiveNoFileComp
		})

	return cmd
}

func buildCommandRunOpts(cmd *cobra.Command, baseOpts []Option, themeName string) ([]Option, error) {
	runOpts := append([]Option(nil), baseOpts...)
	runOpts = append(runOpts, withExcludeCmd(cmd))
	if themeName != "" {
		if _, ok := theme.Get(themeName); !ok {
			return nil, fmt.Errorf("cobra-explorer: unknown theme %q (available: %s)",
				themeName, strings.Join(theme.Names(), ", "))
		}
		// The user's choice is appended last so it overrides any theme
		// the developer configured via WithThemeName.
		runOpts = append(runOpts, WithThemeName(themeName))
	}
	return runOpts, nil
}

func withExcludeCmd(cmd *cobra.Command) Option {
	return func(c *config) {
		c.excludeCmd = cmd
	}
}
