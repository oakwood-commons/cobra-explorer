package explore

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultTUIOutput_IsStderr(t *testing.T) {
	assert.Equal(t, os.Stderr, defaultTUIOutput,
		"TUI must render to stderr so stdout only carries the emitted command")
}

func TestRun_SeparatesTUIOutputFromEmittedCommand(t *testing.T) {
	// Make root runnable with no flags so zones are [ZoneTree, ZoneCommand].
	// Tab switches to ZoneCommand synchronously and Enter emits the command.
	root := &cobra.Command{
		Use:   "mycli",
		Short: "My CLI",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var stdout, tuiOut bytes.Buffer
	err := run(root, &stdout, &tuiOut, []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader("\t\r")),
		tea.WithWindowSize(100, 30),
	}, WithBinaryName("custom"))
	require.NoError(t, err)

	assert.Equal(t, "custom\n", stdout.String(),
		"stdout must contain only the assembled command with no ANSI/TUI output")
	assert.NotEmpty(t, tuiOut.String(),
		"TUI frames must be written to the TUI output stream (stderr)")
}

func TestRun_QuitEmitsNothingToStdout(t *testing.T) {
	root := &cobra.Command{
		Use:   "mycli",
		Short: "My CLI",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var stdout, tuiOut bytes.Buffer
	err := run(root, &stdout, &tuiOut, []tea.ProgramOption{
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader("q")),
		tea.WithWindowSize(100, 30),
	})
	require.NoError(t, err)

	assert.Empty(t, stdout.String(), "quitting without Enter must not write to stdout")
}

func TestNewCommand_ExcludesItselfEvenWhenRenamed(t *testing.T) {
	root := &cobra.Command{Use: "mycli", Short: "My CLI"}
	tuiCmd := NewCommand(root)
	tuiCmd.Use = "tui"
	dataCmd := &cobra.Command{Use: "data", Short: "Data"}
	dataCmd.AddCommand(&cobra.Command{
		Use:  "explore",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	})
	root.AddCommand(tuiCmd, dataCmd)

	runOpts, err := buildCommandRunOpts(tuiCmd, nil, "")
	require.NoError(t, err)

	m := newModel(root, runOpts...)
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	// Check rendered tree excludes renamed "tui" while keeping "data".
	view := tm.View().Content
	assert.NotContains(t, view, "tui")
	assert.Contains(t, view, "data")

	// Expand "data" in tree to verify nested "explore" subcommand is preserved.
	tm, _ = tm.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	tm, cmd := tm.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if cmd != nil {
		tm, _ = tm.Update(cmd())
	}
	assert.Contains(t, tm.View().Content, "explore")
}
