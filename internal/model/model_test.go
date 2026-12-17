package model_test

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oakwood-commons/cobra-explorer/internal/clipboard"
	"github.com/oakwood-commons/cobra-explorer/internal/model"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// fixtureRoot builds a cobra tree with a runnable command that has flags
// (deploy) and one without flags (status).
func fixtureRoot() *cobra.Command {
	root := &cobra.Command{Use: "mycli", Short: "My CLI"}

	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy the app",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().StringP("name", "n", "", "deployment name")
	_ = deploy.MarkFlagRequired("name")
	deploy.Flags().BoolP("verbose", "v", false, "verbose output")
	deploy.Flags().String("region", "us-east", "target region")

	status := &cobra.Command{
		Use:   "status",
		Short: "Show status",
		RunE:  func(cmd *cobra.Command, _ []string) error { cmd.Print("all good"); return nil },
	}

	root.AddCommand(deploy, status)
	return root
}

func findNode(t *testing.T, root *cobra.Command, name string) *tree.CommandNode {
	t.Helper()
	treeRoot := tree.BuildTree(root, tree.BuildOptions{ExcludeNames: []string{"explore"}})
	for _, ch := range treeRoot.Children {
		if ch.Name == name {
			return ch
		}
	}
	t.Fatalf("node %q not found", name)
	return nil
}

// ready constructs a model and sends an initial window size so it is renderable.
func ready(root *cobra.Command, opts model.Options) model.Model {
	m := model.New(root, opts)
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return tm.(model.Model)
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		r := []rune(s)
		return tea.KeyPressMsg{Code: r[0], Text: s}
	}
}

func TestNew_UsesRootNameAsBinary(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	assert.Contains(t, m.View().Content, "mycli")
}

func TestNew_BinaryNameOverride(t *testing.T) {
	root := fixtureRoot()
	m := ready(root, model.Options{BinaryName: "custom"})
	view := m.View().Content
	assert.Contains(t, view, "custom")
	assert.NotContains(t, view, "mycli", "binary name override should replace root name everywhere")

	// Navigate to "status" via the tree (j -> deploy, j -> status, Enter -> select)
	// so the command uses the tree built with BinaryName: "custom".
	for _, k := range []string{"j", "j", "enter"} {
		var cmd tea.Cmd
		tm, cmd := m.Update(key(k))
		m = tm.(model.Model)
		if cmd != nil {
			tm, _ = m.Update(cmd())
			m = tm.(model.Model)
		}
	}

	assert.Contains(t, m.View().Content, "custom status")
	_, cmd := m.Update(key("enter"))
	require.NotNil(t, cmd)
	exitMsg, ok := cmd().(model.ExitCommandMsg)
	require.True(t, ok, "expected ExitCommandMsg")
	assert.Equal(t, "custom status", exitMsg.Command)
}

func TestInit_RequestsBackgroundColorUnlessThemeSet(t *testing.T) {
	autoModel := model.New(fixtureRoot(), model.Options{})
	assert.NotNil(t, autoModel.Init(), "Init should request terminal background color when no theme is set")

	explicitModel := model.New(fixtureRoot(), model.Options{
		Theme:    theme.Light(),
		ThemeSet: true,
	})
	assert.Nil(t, explicitModel.Init(), "Init must not request background color when a theme was explicitly set")
}

func TestView_BeforeReady(t *testing.T) {
	m := model.New(fixtureRoot(), model.Options{})
	assert.Equal(t, "Initializing...", m.View().Content)
}

func TestWindowSize_MakesReady(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	assert.NotEqual(t, "Initializing...", m.View().Content)
	assert.Contains(t, m.View().Content, "Commands")
}

func TestCtrlC_Quits(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	_, cmd := m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestQ_QuitsFromTreeZone(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	_, cmd := m.Update(key("q"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestQ_QuitsFromFlagsZone(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)
	// Selecting a command with flags focuses the flags zone.
	require.Contains(t, m.View().Content, "Enter: edit")

	_, cmd := m.Update(key("q"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestTab_CyclesZones(t *testing.T) {
	// Select the runnable "deploy" so multiple zones exist.
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// After selecting a command with flags, footer shows the flags-zone hint.
	assert.Contains(t, m.View().Content, "Enter: edit")

	// Tab to the next zone (command bar) → footer hint changes.
	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "copy")
}

func TestSelectRunnableWithoutFlags_FocusesCommandZone(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
	m = tm.(model.Model)
	// Command bar should show the assembled command.
	assert.Contains(t, m.View().Content, "mycli status")
}

func TestCommandZone_EnterEmitsExitCommand(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// status has no required flags → immediately valid; zone becomes command.
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
	m = tm.(model.Model)

	_, cmd := m.Update(key("enter"))
	require.NotNil(t, cmd)
	exitMsg, ok := cmd().(model.ExitCommandMsg)
	require.True(t, ok, "expected ExitCommandMsg")
	assert.Equal(t, "mycli status", exitMsg.Command)

	// Feeding ExitCommandMsg back sets ExitCommand and quits.
	tm, quitCmd := m.Update(exitMsg)
	m = tm.(model.Model)
	assert.Equal(t, "mycli status", m.ExitCommand())
	require.NotNil(t, quitCmd)
	assert.IsType(t, tea.QuitMsg{}, quitCmd())
}

func TestCommandZone_CopyShowsFeedback(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{Clipboard: &mockClipboard{available: true}})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
	m = tm.(model.Model)

	tm, cmd := m.Update(key("c"))
	m = tm.(model.Model)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Copied")
}

// TestCommandZone_CopyBadgeVisibleWhenOverflowed verifies that the copied
// confirmation stays visible even when the command overflows the bar and is
// scrolled to the start (the badge is pinned to the right, not appended to the
// scrollable text).
func TestCommandZone_CopyBadgeVisibleWhenOverflowed(t *testing.T) {
	m := model.New(fixtureRoot(), model.Options{Clipboard: &mockClipboard{available: true}})
	// Narrow terminal so the command string overflows the command bar.
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	m = tm.(model.Model)

	// Select deploy, which has a required flag and therefore a long
	// "[missing: name]" suffix that overflows a 40-column bar.
	tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Focus the command zone.
	for !strings.Contains(m.View().Content, "c: copy") {
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)
	}

	// Ensure we are scrolled to the very start.
	tm, _ = m.Update(key("0"))
	m = tm.(model.Model)

	tm, cmd := m.Update(key("c"))
	m = tm.(model.Model)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "Copied", "copied badge should be visible while scrolled to start")
}

func TestCommandZone_EnterBlockedWhenRequiredFlagMissing(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// deploy requires --name. Select then tab to command zone.
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)
	tm, _ = m.Update(key("tab")) // flags → command
	m = tm.(model.Model)

	_, cmd := m.Update(key("enter"))
	// Invalid command → no exit command emitted.
	assert.Nil(t, cmd)

	// The command bar warns about the missing flag.
	assert.Contains(t, m.View().Content, "missing")
}

func TestFlagEdit_SetsValue(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Flags zone, cursor on required "name" (required flags sort first).
	// Enter to begin editing a text flag.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	for _, r := range "prod" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	// Commit with enter.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	// Command bar reflects the new flag value using the flag's shorthand.
	assert.Contains(t, m.View().Content, "-n prod")
}

func TestFlagEdit_EscCancels(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	tm, _ = m.Update(key("enter")) // start editing name
	m = tm.(model.Model)
	for _, r := range "temp" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("esc")) // cancel
	m = tm.(model.Model)

	// name remains unset → still flagged as missing.
	assert.Contains(t, m.View().Content, "missing")
	assert.NotContains(t, m.View().Content, "--name temp")
}

// TestFlagEdit_QTypesInsteadOfQuitting verifies that once Enter starts editing
// a field, global shortcuts such as "q" belong to the field, and that they work
// again as soon as the edit is committed.
func TestFlagEdit_QTypesInsteadOfQuitting(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	tm, _ = m.Update(key("enter")) // start editing "name"
	m = tm.(model.Model)

	tm, cmd := m.Update(key("q"))
	m = tm.(model.Model)
	assert.Nil(t, cmd, "q must not quit while a field is being edited")

	tm, _ = m.Update(key("enter")) // commit
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "-n q", "q should have been typed into the field")

	// The edit is over, so shortcuts work again.
	_, cmd = m.Update(key("q"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

func TestFlagEdit_CtrlCQuits(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	tm, _ = m.Update(key("enter")) // start editing "name"
	m = tm.(model.Model)

	_, cmd := m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())
}

// TestFlagEdit_ShortcutsBlockedOnlyWhileEditing verifies the rule for every
// input widget: Enter puts text, numeric, slice, choice and count flags into
// edit mode (where "q" is not a shortcut), while a bool flag is toggled by
// Enter and never enters edit mode (so "q" still quits).
func TestFlagEdit_ShortcutsBlockedOnlyWhileEditing(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(c *cobra.Command)
		wantEditing bool
	}{
		{"text", func(c *cobra.Command) { c.Flags().String("f", "", "text flag") }, true},
		{"int", func(c *cobra.Command) { c.Flags().Int("f", 0, "int flag") }, true},
		{"slice", func(c *cobra.Command) { c.Flags().StringSlice("f", nil, "slice flag") }, true},
		{"count", func(c *cobra.Command) { c.Flags().CountP("f", "f", "count flag") }, true},
		{"choice", func(c *cobra.Command) {
			c.Flags().String("f", "", "choice flag")
			_ = c.Flags().SetAnnotation("f", cobra.BashCompCustom, []string{"a", "b"})
		}, true},
		{"bool", func(c *cobra.Command) { c.Flags().Bool("f", false, "bool flag") }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := &cobra.Command{Use: "mycli"}
			run := &cobra.Command{
				Use:   "run",
				Short: "Run",
				RunE:  func(_ *cobra.Command, _ []string) error { return nil },
			}
			tt.setup(run)
			root.AddCommand(run)

			m := ready(root, model.Options{})
			tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "run")})
			m = tm.(model.Model)

			tm, _ = m.Update(key("enter"))
			m = tm.(model.Model)

			tm, cmd := m.Update(key("q"))
			m = tm.(model.Model)
			if !tt.wantEditing {
				require.NotNil(t, cmd, "q should quit when no field is being edited")
				assert.IsType(t, tea.QuitMsg{}, cmd())
				return
			}
			assert.Nil(t, cmd, "q must not quit while a field is being edited")
			assert.Contains(t, m.View().Content, "Enter/Tab: confirm", "field should still be in edit mode")
		})
	}
}

func TestFlagToggle_Bool(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Move cursor down to the "verbose" bool flag, then toggle with space.
	// Flags are alphabetical: name(required), region, verbose.
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "--verbose")
}

func TestFlagToggle_BoolDefaultTrue(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	run := &cobra.Command{
		Use:   "run",
		Short: "Run",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	run.Flags().BoolP("color", "c", true, "enable color")
	root.AddCommand(run)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "run")})
	m = tm.(model.Model)

	// Initially matches default (true): flag is omitted from command bar.
	assert.NotContains(t, m.View().Content, "-c=false")

	// Toggle off: emits -c=false.
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "-c=false")

	// Toggle back on: matches default again and is omitted.
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "-c=false")
	assert.NotContains(t, m.View().Content, "mycli run -c")
}

func TestFlagEdit_ClearUnsetsRequiredFlag(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Set required flag "name" to "prod".
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "prod" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	require.Contains(t, m.View().Content, "-n prod")
	require.NotContains(t, m.View().Content, "missing")

	// Re-open, clear with Ctrl+U, and commit: flag becomes unset (missing again).
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "missing")
	assert.NotContains(t, m.View().Content, "-n ")
}

func TestFlagEdit_CountEmitsRepeatedShorthand(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	run := &cobra.Command{
		Use:   "run",
		Short: "Run",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	run.Flags().CountP("verbose", "v", "verbosity")
	root.AddCommand(run)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "run")})
	m = tm.(model.Model)

	// Start editing count flag, increment twice, commit.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("+"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("+"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "mycli run -vv")
}

func TestHighlight_UpdatesDescription(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandHighlightedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Deploy the app")
}

func TestView_ContainsFooterHints(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// Tree zone is default; footer mentions navigation and quit.
	view := m.View().Content
	assert.True(t, strings.Contains(view, "navigate") || strings.Contains(view, "quit"))
}

func TestFlagsZone_ShowsFlagDetail(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Cursor starts on the required "name" flag; detail panel shows its metadata.
	view := m.View().Content
	assert.Contains(t, view, "deployment name") // usage
	assert.Contains(t, view, "Required: yes")
}

func TestFlagsZone_DetailShowsDefaultAndInherited(t *testing.T) {
	// Dedicated root with a persistent (inherited) flag on the parent.
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().String("config", "", "config file path")
	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().String("region", "us-east", "target region")
	root.AddCommand(deploy)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
	m = tm.(model.Model)

	// Flags (alphabetical, inherited last): region(0), config(1, inherited).
	// Cursor starts on "region" which has a default value.
	assert.Contains(t, m.View().Content, "Default: us-east")

	// Move to inherited "config" flag.
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Inherited: yes")
}

// TestFlagsZone_LongUsageDoesNotOverflow guards against a regression where a
// flag with a usage string wider than the details panel was rendered unwrapped,
// widening the panel past the terminal and forcing the whole view to wrap onto
// far more rows than the terminal has ("blowing up" the layout).
func TestFlagsZone_LongUsageDoesNotOverflow(t *testing.T) {
	longUsage := "a comma separated list of key=value tags to attach to every " +
		"resource created during this deployment so that they can be tracked " +
		"and billed appropriately across every team in the organization"

	root := &cobra.Command{Use: "mycli"}
	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().StringSlice("tags", nil, longUsage)
	root.AddCommand(deploy)

	sizes := []struct{ w, h int }{{120, 40}, {100, 30}, {80, 24}}
	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			m := model.New(root, model.Options{})
			tm, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			m = tm.(model.Model)
			// Selecting a runnable command with flags focuses the flags zone,
			// so the details panel renders the flag usage.
			tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
			m = tm.(model.Model)

			lines := strings.Split(m.View().Content, "\n")
			assert.LessOrEqualf(t, len(lines), sz.h,
				"view has %d rows, exceeds terminal height %d", len(lines), sz.h)
			for i, line := range lines {
				assert.LessOrEqualf(t, lipgloss.Width(line), sz.w,
					"row %d width %d exceeds terminal width %d", i, lipgloss.Width(line), sz.w)
			}
		})
	}
}

// TestDescription_LongLinesWrap guards against a regression where the details
// panel cut long description lines off at the panel edge instead of wrapping
// them, silently dropping the end of the sentence.
func TestDescription_LongLinesWrap(t *testing.T) {
	long := "This sentence is deliberately longer than the details panel so that " +
		"its final words, zebra quokka narwhal, are only visible if the text " +
		"wraps instead of being cut off at the panel edge."

	root := &cobra.Command{Use: "mycli"}
	root.AddCommand(&cobra.Command{
		Use:   "serve",
		Short: "Serve",
		Long:  long,
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	})

	sizes := []struct{ w, h int }{{120, 40}, {100, 30}, {80, 24}}
	for _, sz := range sizes {
		t.Run(fmt.Sprintf("%dx%d", sz.w, sz.h), func(t *testing.T) {
			m := model.New(root, model.Options{})
			tm, _ := m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
			m = tm.(model.Model)
			tm, _ = m.Update(tree.CommandHighlightedMsg{Node: findNode(t, root, "serve")})
			m = tm.(model.Model)

			view := m.View().Content
			for _, word := range strings.Fields(long) {
				assert.Containsf(t, view, word, "word %q was cut off", word)
			}
		})
	}
}

func TestTreeZone_NavigationForwardsToTree(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// In tree zone, "j" forwards to the tree model and emits a highlight cmd.
	_, cmd := m.Update(key("j"))
	require.NotNil(t, cmd)
	msg := cmd()
	hl, ok := msg.(tree.CommandHighlightedMsg)
	require.True(t, ok)

	// Feeding the highlight back updates the description panel.
	tm, _ := m.Update(hl)
	m = tm.(model.Model)
	assert.NotEmpty(t, m.View().Content)
}

func TestDescZone_ScrollingDoesNotPanic(t *testing.T) {
	// Command with a long description so the desc zone is scrollable/focusable.
	root := &cobra.Command{Use: "mycli"}
	long := strings.Repeat("This is a long line of documentation text.\n", 50)
	cmd := &cobra.Command{
		Use:   "docs",
		Short: "Docs command",
		Long:  long,
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(cmd)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandHighlightedMsg{Node: findNode(t, root, "docs")})
	m = tm.(model.Model)

	// Tab until we reach the desc zone, then scroll.
	for i := 0; i < 3; i++ {
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)
	}
	for _, k := range []string{"j", "k", "d", "u"} {
		tm, _ = m.Update(key(k))
		m = tm.(model.Model)
	}
	assert.NotEmpty(t, m.View().Content)
}

func TestFlagEdit_InvalidValueBlocksCommitAndShowsError(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	run := &cobra.Command{
		Use:  "serve",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	run.Flags().Uint16P("port", "p", 8080, "port to listen on")
	root.AddCommand(run)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "serve")})
	m = tm.(model.Model)

	// Start editing --port, type an invalid value, press Enter.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "abc" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	// Commit must be blocked: error displayed, invalid value not emitted.
	view := m.View().Content
	assert.Contains(t, view, "expected uint16")
	assert.NotContains(t, view, "-p abc")

	// Non-fixing keys (like arrow movement) must keep the error visible.
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "expected uint16")

	// Esc cancels and clears the error cleanly.
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "expected uint16")

	// Valid integer commits cleanly.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "9090" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "-p 9090")
}

func TestModel_FlagGroupsBlockEnterAndShowDetail(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	cmd := &cobra.Command{
		Use:  "export",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	cmd.Flags().Bool("json", false, "json format")
	cmd.Flags().Bool("yaml", false, "yaml format")
	cmd.MarkFlagsMutuallyExclusive("json", "yaml")
	root.AddCommand(cmd)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "export")})
	m = tm.(model.Model)

	// Flag detail for "json" shows mutually exclusive peer "--yaml".
	assert.Contains(t, m.View().Content, "Mutually exclusive with: --yaml")

	// Toggle both --json and --yaml on.
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "mutually exclusive")

	// Tab to command bar and press Enter: blocked because group rule is violated.
	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	_, exitCmd := m.Update(key("enter"))
	assert.Nil(t, exitCmd, "Enter must be blocked while mutually exclusive flags are both set")
}

func TestModel_DeprecatedCommandShown(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	old := &cobra.Command{
		Use:        "legacy",
		Short:      "Old command",
		Deprecated: "use modern instead",
		RunE:       func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(old)

	m := ready(root, model.Options{})
	// Move down in tree to the deprecated command.
	tm, cmd := m.Update(key("j"))
	m = tm.(model.Model)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)

	view := m.View().Content
	assert.Contains(t, view, "legacy")
	assert.Contains(t, view, "DEPRECATED: use modern instead")
}

func TestModel_UseLineShownInDetails(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	setCmd := &cobra.Command{
		Use:   "set [key] [value]",
		Short: "Set a config value",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(setCmd)

	m := ready(root, model.Options{})
	tm, cmd := m.Update(key("j"))
	m = tm.(model.Model)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "Usage: demo set [key] [value]")
}

func TestModel_ExcludeCmdPreservesNestedExplore(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	tuiCmd := &cobra.Command{Use: "tui", Short: "Explorer"}
	dataCmd := &cobra.Command{Use: "data", Short: "Data"}
	nestedExplore := &cobra.Command{Use: "explore", Short: "Explore data"}
	dataCmd.AddCommand(nestedExplore)
	root.AddCommand(tuiCmd, dataCmd)

	m := ready(root, model.Options{ExcludeCmd: tuiCmd})
	view := m.View().Content
	assert.NotContains(t, view, "tui")
	assert.Contains(t, view, "data")

	// Expand "data" in tree: nested "explore" must still exist.
	tm, _ := m.Update(key("j"))
	m = tm.(model.Model)
	tm, cmd := m.Update(key("l"))
	m = tm.(model.Model)
	if cmd != nil {
		tm, _ = m.Update(cmd())
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "explore")
}

func TestModel_PositionalArgs_ConfigSetExactArgs(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	setCmd := &cobra.Command{
		Use:   "set [key] [value]",
		Short: "Set a configuration value",
		Args:  cobra.ExactArgs(2),
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	setCmd.Flags().BoolP("global", "g", false, "global config")
	root.AddCommand(setCmd)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "set")})
	m = tm.(model.Model)

	view := m.View().Content
	assert.Contains(t, view, "Arguments & Flags")
	assert.Contains(t, view, "arg: key")
	assert.Contains(t, view, "accepts 2 arg(s)")

	// Tab to command bar: Enter must be blocked when 0 args are entered.
	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	_, exitCmd := m.Update(key("enter"))
	assert.Nil(t, exitCmd, "Enter must be blocked while ExactArgs(2) is unsatisfied")

	// Shift+Tab back to inputs zone, edit slot 0 ("key") -> "theme".
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "theme" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	// Start editing slot 1 ("value"), type "oops", cancel with Esc.
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "oops" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "oops")

	// Edit slot 1 ("value") -> "hello world" and commit.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "hello world" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	// Also toggle --global flag (row index 2) with Space.
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key(" "))
	m = tm.(model.Model)

	// Tab to command bar and press Enter: valid command emitted with POSIX quoting.
	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	_, exitCmd = m.Update(key("enter"))
	require.NotNil(t, exitCmd)
	exitMsg, ok := exitCmd().(model.ExitCommandMsg)
	require.True(t, ok)
	assert.Equal(t, "demo set -g theme 'hello world'", exitMsg.Command)
}

func TestModel_PositionalArgs_ValidArgsChoice(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	comp := &cobra.Command{
		Use:       "completion",
		ValidArgs: []string{"bash", "zsh"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		RunE:      func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(comp)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "completion")})
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "Arguments")
	assert.Contains(t, m.View().Content, "bash")

	// Enter edit mode on Choice, move down to "bash", commit.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "demo completion bash")
}

func TestModel_PositionalArgs_ExactArgsWithoutUsePlaceholders(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	del := &cobra.Command{
		Use:  "delete",
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(del)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "delete")})
	m = tm.(model.Model)

	// Synthesizes variadic <args...> slot even though cmd.Use had no placeholders.
	assert.Contains(t, m.View().Content, "<args...>")

	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "a,b" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	_, exitCmd := m.Update(key("enter"))
	require.NotNil(t, exitCmd)
	exitMsg, ok := exitCmd().(model.ExitCommandMsg)
	require.True(t, ok)
	assert.Equal(t, "demo delete a b", exitMsg.Command)
}

func TestModel_PositionalArgs_EmptyEarlierSlotBlocksEmit(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	getCmd := &cobra.Command{
		Use:  "get [type] [name]",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(getCmd)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "get")})
	m = tm.(model.Model)

	// Skip slot 0 ("type") and fill only slot 1 ("name") -> "web".
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "web" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)

	assert.Contains(t, m.View().Content, "type must be set before name")

	// Tab to command bar: Enter must be blocked even though len(Args) == 1 satisfies RangeArgs(1, 2).
	tm, _ = m.Update(key("tab"))
	m = tm.(model.Model)
	_, exitCmd := m.Update(key("enter"))
	assert.Nil(t, exitCmd, "Enter must be blocked when an earlier positional slot is empty")
}

func TestModel_TreeFocusFollowsActiveZone(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// Initially in ZoneTree: tree cursor renders focused style (bold + accent).
	treeFocusedView := m.View().Content

	// Select status (focuses ZoneCommand): tree becomes unfocused, changing cursor styling.
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
	m = tm.(model.Model)
	// Return highlight to root via Tab to ZoneTree vs ZoneCommand.
	tm, _ = m.Update(key("tab")) // back to ZoneTree
	m = tm.(model.Model)
	assert.NotEmpty(t, treeFocusedView)

	focusedRootView := m.View().Content
	tm, _ = m.Update(key("tab")) // to ZoneCommand
	m = tm.(model.Model)
	unfocusedRootView := m.View().Content
	assert.NotEqual(t, focusedRootView, unfocusedRootView)
}

func TestModel_FlagDetailScrollableWithPgDown(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	cmd := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	longUsage := strings.Repeat("Line of flag docs.\n", 20) + "FINAL_SENTINEL_WORD"
	cmd.Flags().String("config", "", longUsage)
	root.AddCommand(cmd)

	m := model.New(root, model.Options{})
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m = tm.(model.Model)
	tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
	m = tm.(model.Model)

	// Initially at top of long flag detail: sentinel at bottom is scrolled out of view.
	assert.NotContains(t, m.View().Content, "FINAL_SENTINEL_WORD")

	// Scroll flag details down while staying in ZoneFlags.
	for range 20 {
		tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "FINAL_SENTINEL_WORD")
}

func TestModel_DraftRetainedAcrossTreeNavigation(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	// Navigate down to "deploy" via tree and select it.
	for _, k := range []string{"j", "enter"} {
		tm, cmd := m.Update(key(k))
		m = tm.(model.Model)
		if cmd != nil {
			tm, _ = m.Update(cmd())
			m = tm.(model.Model)
		}
	}

	// Edit required --name flag -> "prod".
	tm, _ := m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "prod" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	require.Contains(t, m.View().Content, "-n prod")

	// Return to ZoneTree, move down to "status", then back up to "deploy".
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	m = tm.(model.Model)
	for _, k := range []string{"j", "k"} {
		tm, cmd := m.Update(key(k))
		m = tm.(model.Model)
		if cmd != nil {
			tm, _ = m.Update(cmd())
			m = tm.(model.Model)
		}
	}
	assert.Contains(t, m.View().Content, "-n prod", "entered flag values should persist when navigating away and back")
}

func TestModel_LazyCompletionSuggestionsLoadedOnEdit(t *testing.T) {
	calls := 0
	root := &cobra.Command{Use: "mycli"}
	cmd := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	cmd.Flags().String("env", "", "target environment")
	require.NoError(t, cmd.RegisterFlagCompletionFunc("env",
		func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			calls++
			return []string{"production", "staging"}, cobra.ShellCompDirectiveNoFileComp
		}))
	root.AddCommand(cmd)

	m := ready(root, model.Options{})
	assert.Equal(t, 0, calls, "startup must not invoke completion callbacks")

	// Navigate to deploy via tree so model uses the tree built with CompletionFunc.
	for _, k := range []string{"j", "enter"} {
		tm, cmdMsg := m.Update(key(k))
		m = tm.(model.Model)
		if cmdMsg != nil {
			tm, _ = m.Update(cmdMsg())
			m = tm.(model.Model)
		}
	}
	assert.Equal(t, 0, calls, "merely focusing command must not invoke completion callbacks")

	// Press Enter on --env: triggers async tea.Cmd.
	tm, sugCmd := m.Update(key("enter"))
	m = tm.(model.Model)
	require.NotNil(t, sugCmd)

	// Leaving and re-entering edit mode while the first request is still in
	// flight must NOT schedule a second concurrent callback.
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	tm, dupCmd := m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Nil(t, dupCmd, "in-flight completion request must be deduplicated")

	tm, _ = m.Update(sugCmd())
	m = tm.(model.Model)
	assert.Equal(t, 1, calls)

	// Type "pr", press Right to accept "production", commit with Enter.
	for _, r := range "pr" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	m = tm.(model.Model)
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "--env production")

	// Re-opening --env uses cached suggestions without re-invoking callback.
	_, sugCmd = m.Update(key("enter"))
	assert.Nil(t, sugCmd)
	assert.Equal(t, 1, calls)
}

func TestModel_CountStepperDirectPlusMinus(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	run := &cobra.Command{
		Use:  "run",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	run.Flags().CountP("verbose", "v", "verbosity")
	root.AddCommand(run)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "run")})
	m = tm.(model.Model)

	// Increment directly with '+' without entering edit mode.
	tm, _ = m.Update(key("+"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("+"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "mycli run -vv")

	tm, _ = m.Update(key("-"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "mycli run -v")
	assert.NotContains(t, m.View().Content, "-vv")
}

func TestModel_NarrowTerminalBoundsCheck(t *testing.T) {
	cases := []struct {
		name     string
		w, h     int
		tooSmall bool
	}{
		{"narrow but usable 40x20", 40, 20, false},
		{"too short 40x10", 40, 10, true},
		{"too narrow 25x20", 25, 20, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := model.New(fixtureRoot(), model.Options{})
			tm, _ := m.Update(tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
			m = tm.(model.Model)

			view := m.View().Content
			if tc.tooSmall {
				assert.Contains(t, view, "Terminal too small")
			}
			lines := strings.Split(view, "\n")
			assert.LessOrEqualf(t, len(lines), tc.h, "rows=%d exceeds height=%d", len(lines), tc.h)
			for i, line := range lines {
				assert.LessOrEqualf(t, lipgloss.Width(line), tc.w, "row %d width=%d exceeds width=%d", i, lipgloss.Width(line), tc.w)
			}
		})
	}
}

type mockClipboard struct {
	available bool
	writeErr  error
	written   string
}

func (c *mockClipboard) Available() bool { return c.available }
func (c *mockClipboard) Write(text string) error {
	c.written = text
	return c.writeErr
}

func TestCommandZone_CopyStatusAndOSC52(t *testing.T) {
	t.Run("native clipboard success runs async, shows Copied, and emits OSC 52", func(t *testing.T) {
		clip := &mockClipboard{available: true}
		m := ready(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
		m = tm.(model.Model)

		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		assert.Empty(t, clip.written, "Write must execute asynchronously in tea.Cmd, not inside Update")
		require.NotNil(t, writeCmd)

		tm, oscCmd := m.Update(writeCmd())
		m = tm.(model.Model)
		assert.Equal(t, "mycli status", clip.written)
		require.NotNil(t, oscCmd)
		assert.Equal(t, tea.SetClipboard("mycli status")(), oscCmd())
		assert.Contains(t, m.View().Content, "✓ Copied")
		assert.NotContains(t, m.View().Content, "OSC 52")
	})

	t.Run("unavailable clipboard falls back immediately to OSC 52 with honest badge", func(t *testing.T) {
		clip := &mockClipboard{available: false, writeErr: clipboard.ErrUnavailable}
		m := ready(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
		m = tm.(model.Model)

		tm, oscCmd := m.Update(key("c"))
		m = tm.(model.Model)
		assert.Empty(t, clip.written, "should not call Write when unavailable")
		require.NotNil(t, oscCmd)
		assert.Equal(t, tea.SetClipboard("mycli status")(), oscCmd())
		assert.Contains(t, m.View().Content, "Sent (OSC 52)")
		assert.NotContains(t, m.View().Content, "✓ Copied")
	})

	t.Run("available clipboard returning ErrUnavailable falls back to OSC 52", func(t *testing.T) {
		clip := &mockClipboard{available: true, writeErr: clipboard.ErrUnavailable}
		m := ready(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
		m = tm.(model.Model)

		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		require.NotNil(t, writeCmd)

		tm, oscCmd := m.Update(writeCmd())
		m = tm.(model.Model)
		require.NotNil(t, oscCmd)
		assert.Equal(t, tea.SetClipboard("mycli status")(), oscCmd())
		assert.Contains(t, m.View().Content, "Sent (OSC 52)")
	})

	t.Run("native clipboard write failure shows error badge and falls back to OSC 52", func(t *testing.T) {
		clip := &mockClipboard{available: true, writeErr: errors.New("display unavailable")}
		m := ready(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
		m = tm.(model.Model)

		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		require.NotNil(t, writeCmd)

		tm, oscCmd := m.Update(writeCmd())
		m = tm.(model.Model)
		require.NotNil(t, oscCmd)
		assert.Equal(t, tea.SetClipboard("mycli status")(), oscCmd())
		view := m.View().Content
		assert.Contains(t, view, "✗ Failed (OSC 52)")
		assert.NotContains(t, view, "✓ Copied")
	})

	t.Run("stale async copy result ignored after command changes", func(t *testing.T) {
		clip := &mockClipboard{available: true}
		m := ready(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
		m = tm.(model.Model)

		tm, _ = m.Update(key("tab")) // command zone
		m = tm.(model.Model)
		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		require.NotNil(t, writeCmd)
		staleMsg := writeCmd() // captured for "mycli deploy"

		// Edit flag before the async copy result arrives.
		tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		m = tm.(model.Model)
		tm, _ = m.Update(key("enter"))
		m = tm.(model.Model)
		for _, r := range "prod" {
			tm, _ = m.Update(key(string(r)))
			m = tm.(model.Model)
		}
		tm, _ = m.Update(key("enter"))
		m = tm.(model.Model)
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)

		tm, oscCmd := m.Update(staleMsg)
		m = tm.(model.Model)
		assert.Nil(t, oscCmd)
		assert.NotContains(t, m.View().Content, "✓ Copied")
	})

	t.Run("editing bool flag or positional arg clears stale Copied badge", func(t *testing.T) {
		root := &cobra.Command{Use: "demo"}
		setCmd := &cobra.Command{
			Use:  "set [key]",
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		}
		setCmd.Flags().BoolP("global", "g", false, "global config")
		root.AddCommand(setCmd)

		clip := &mockClipboard{available: true}
		m := ready(root, model.Options{Clipboard: clip})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "set")})
		m = tm.(model.Model)

		// Copy in command zone.
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)
		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		tm, _ = m.Update(writeCmd())
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "✓ Copied")

		// Edit positional arg via Enter commit -> clears badge.
		tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		m = tm.(model.Model)
		tm, _ = m.Update(key("enter"))
		m = tm.(model.Model)
		tm, _ = m.Update(key("k"))
		m = tm.(model.Model)
		tm, _ = m.Update(key("enter"))
		m = tm.(model.Model)
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)
		assert.NotContains(t, m.View().Content, "✓ Copied")

		// Re-copy, then toggle bool flag via Space -> clears badge.
		tm, writeCmd = m.Update(key("c"))
		m = tm.(model.Model)
		tm, _ = m.Update(writeCmd())
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "✓ Copied")

		tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		m = tm.(model.Model)
		tm, _ = m.Update(key("j"))
		m = tm.(model.Model)
		tm, _ = m.Update(key(" "))
		m = tm.(model.Model)
		tm, _ = m.Update(key("tab"))
		m = tm.(model.Model)
		assert.NotContains(t, m.View().Content, "✓ Copied")
	})

	t.Run("widest copy badge fits narrow 40x20 terminal bounds", func(t *testing.T) {
		clip := &mockClipboard{available: true, writeErr: errors.New("boom")}
		m := model.New(fixtureRoot(), model.Options{Clipboard: clip})
		tm, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
		m = tm.(model.Model)
		tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "status")})
		m = tm.(model.Model)

		tm, writeCmd := m.Update(key("c"))
		m = tm.(model.Model)
		tm, _ = m.Update(writeCmd())
		m = tm.(model.Model)

		view := m.View().Content
		assert.Contains(t, view, "✗ Failed (OSC 52)")
		lines := strings.Split(view, "\n")
		assert.LessOrEqual(t, len(lines), 20)
		for i, line := range lines {
			assert.LessOrEqualf(t, lipgloss.Width(line), 40, "row %d exceeds 40 cols", i)
		}
	})
}

func TestModel_TreeSearchCapturesShortcutsAndKeepsFilter(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	run := &cobra.Command{Use: "run", Short: "Run tasks"}
	queryCmd := &cobra.Command{
		Use:   "query",
		Short: "Run a database query",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	queryCmd.Flags().String("sql", "", "SQL statement")
	run.AddCommand(queryCmd)
	root.AddCommand(run)

	m := ready(root, model.Options{})
	// Press '/' in ZoneTree to open search; typing 'q' must type into search, NOT quit.
	tm, cmd := m.Update(key("/"))
	m = tm.(model.Model)
	assert.Nil(t, cmd)

	tm, cmd = m.Update(key("q"))
	m = tm.(model.Model)
	assert.NotNil(t, cmd, "typing query emits CommandHighlightedMsg, not Quit")
	if cmd != nil {
		msg := cmd()
		assert.NotEqual(t, tea.QuitMsg{}, msg, "q must not quit while tree search is active")
		tm, _ = m.Update(msg)
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "Commands [/q]")

	// Enter selects "query" (moves to ZoneFlags) while keeping tree filter badge visible.
	tm, cmd = m.Update(key("enter"))
	m = tm.(model.Model)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	view := m.View().Content
	assert.Contains(t, view, "Commands [/q]")
	assert.Contains(t, view, "--sql")

	// Ctrl+C still quits even while tree search is open; returning to filtered
	// tree shows "Esc: clear search" in the footer.
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Esc: clear search")
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	_, quitCmd := m.Update(key("ctrl+c"))
	require.NotNil(t, quitCmd)
	assert.IsType(t, tea.QuitMsg{}, quitCmd())
}

func TestModel_FlagsSearchAndFilterToggles(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().String("config", "", "global config file")
	root.PersistentFlags().Bool("verbose", false, "global verbose")

	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy service",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().StringP("name", "n", "", "service name")
	require.NoError(t, deploy.MarkFlagRequired("name"))
	deploy.Flags().IntP("port", "p", 8080, "HTTP listen port")

	other := &cobra.Command{
		Use:   "other",
		Short: "Other command",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	other.Flags().String("target", "", "other target")
	root.AddCommand(deploy, other)

	m := ready(root, model.Options{})
	// Navigate to deploy via tree so selectNode runs on real tree nodes.
	for _, k := range []string{"j", "enter"} {
		tm, cmd := m.Update(key(k))
		m = tm.(model.Model)
		if cmd != nil {
			tm, _ = m.Update(cmd())
			m = tm.(model.Model)
		}
	}
	require.Contains(t, m.View().Content, "--config")
	require.Contains(t, m.View().Content, "--port")

	// Toggle 'i' (hide inherited global flags): config & verbose disappear, badge "[local]" shown.
	tm, _ := m.Update(key("i"))
	m = tm.(model.Model)
	view := m.View().Content
	assert.Contains(t, view, "[local]")
	assert.NotContains(t, view, "--config")
	assert.Contains(t, view, "--port")

	// Toggle 'r' (required-only): only --name stays visible.
	tm, _ = m.Update(key("r"))
	m = tm.(model.Model)
	view = m.View().Content
	assert.Contains(t, view, "[required]")
	assert.Contains(t, view, "--name")
	assert.NotContains(t, view, "--port")

	// Toggle 'r' off again so all local flags return.
	tm, _ = m.Update(key("r"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "--port")

	// Open '/' flag search, type "port" (typing 'q' would not quit), press Enter to apply search.
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "port" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	typingView := m.View().Content
	assert.Contains(t, typingView, "Type to search")
	assert.Contains(t, typingView, "Enter: apply search")
	assert.Contains(t, typingView, "Esc: cancel search")
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	view = m.View().Content
	assert.Contains(t, view, "[/port]")
	assert.Contains(t, view, "Esc: clear search", "tiered Esc hint should name search while search query is active")
	assert.Contains(t, view, "--port")
	assert.NotContains(t, view, "--name")

	// Editing the filtered flag updates the underlying --port flag accurately!
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range "9090" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "-p 9090")

	// Esc clears flag search while keeping the entered -p 9090 value; with sticky
	// [local] still active, the tiered footer hint switches to "Esc: clear filters".
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "[/port]")
	assert.Contains(t, m.View().Content, "Esc: clear filters")
	assert.Contains(t, m.View().Content, "-p 9090")

	// Switch to another command ("other"): hideInherited ('i') persists across commands,
	// while requiredOnly ('r') and flagQuery ('/') reset cleanly.
	tm, _ = m.Update(key("r")) // turn requiredOnly on before switching
	m = tm.(model.Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}) // back to Tree
	m = tm.(model.Model)
	tm, cmd := m.Update(key("j")) // highlight "other"
	m = tm.(model.Model)
	if cmd != nil {
		tm, _ = m.Update(cmd())
		m = tm.(model.Model)
	}
	view = m.View().Content
	assert.Contains(t, view, "[local]", "hideInherited should persist across command switches")
	assert.NotContains(t, view, "[required]", "requiredOnly must reset on command switch")
	assert.Contains(t, view, "--target")
	assert.NotContains(t, view, "--config")
}

func TestModel_FlagSearchZeroMatchesKeepsZoneFocusable(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)

	// Search for a non-existent flag: panel shows empty-filter hint and doesn't panic.
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "zzz" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "No matching inputs (Esc to cancel search)")
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "No matching inputs (Esc to clear search)")

	// Pressing Enter/Space/j/k on 0 visible rows must not panic, and Esc restores rows.
	for _, k := range []string{"j", "k", "enter", " "} {
		tm, _ = m.Update(key(k))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "--name")

	// Toggling 'r' and 'i' (yielding 0 matches on a command with no required flags)
	// must also be cleared by pressing Esc.
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().Bool("verbose", false, "global verbose")
	cmd := &cobra.Command{
		Use:  "version",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(cmd)

	m2 := ready(root, model.Options{})
	tm, _ = m2.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "version")})
	m2 = tm.(model.Model)
	tm, _ = m2.Update(key("i")) // hide inherited -> 0 visible rows
	m2 = tm.(model.Model)
	tm, _ = m2.Update(key("r")) // required-only -> still 0 visible rows
	m2 = tm.(model.Model)
	require.Contains(t, m2.View().Content, "No matching inputs")
	assert.Contains(t, m2.View().Content, "Esc: clear filters")

	tm, _ = m2.Update(key("esc"))
	m2 = tm.(model.Model)
	view := m2.View().Content
	assert.Contains(t, view, "--verbose", "Esc must clear i/r filters and restore flags")
	assert.NotContains(t, view, "[local]")
	assert.NotContains(t, view, "[required]")
}

func TestModel_FlagSearchEscCancelsAndPositionalArgsFilter(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	cpCmd := &cobra.Command{
		Use:   "cp <source> [dest]",
		Short: "Copy files",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	cpCmd.Flags().Bool("force", false, "overwrite existing destination files")
	root.AddCommand(cpCmd)

	m := ready(root, model.Options{})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "cp")})
	m = tm.(model.Model)

	// Toggle 'r' (required-only): required <source> stays visible, optional [dest] & --force hide.
	tm, _ = m.Update(key("r"))
	m = tm.(model.Model)
	view := m.View().Content
	assert.Contains(t, view, "<source>")
	assert.NotContains(t, view, "[dest]")
	assert.NotContains(t, view, "--force")

	// Toggle 'r' off again, move cursor to [dest], open '/', type "force", then Esc to cancel.
	tm, _ = m.Update(key("r"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("j")) // move to [dest]
	m = tm.(model.Model)
	require.Contains(t, m.View().Content, "arg: dest")

	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "force" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	require.Contains(t, m.View().Content, "--force")

	// Esc during active flag search cancels and restores pre-search cursor ([dest]) & empty query.
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	view = m.View().Content
	assert.Contains(t, view, "arg: dest")
	assert.NotContains(t, view, "[/force]")

	// Positional arg matching via '/' finds <source> and rejects scattered usage prose "oxd".
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "src" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "<source>")
	assert.NotContains(t, m.View().Content, "--force")
}

func TestModel_AutoBackgroundColorDetection(t *testing.T) {
	lightBG := tea.BackgroundColorMsg{Color: color.RGBA{R: 255, G: 255, B: 255, A: 255}}
	darkBG := tea.BackgroundColorMsg{Color: color.RGBA{R: 16, G: 16, B: 20, A: 255}}

	t.Run("switches to light theme on light terminal background", func(t *testing.T) {
		m := ready(fixtureRoot(), model.Options{})
		require.Contains(t, m.View().Content, "theme: dark")

		tm, _ := m.Update(lightBG)
		m = tm.(model.Model)
		assert.Contains(t, m.View().Content, "theme: light")
	})

	t.Run("stays dark on dark terminal background", func(t *testing.T) {
		m := ready(fixtureRoot(), model.Options{})
		tm, _ := m.Update(darkBG)
		m = tm.(model.Model)
		assert.Contains(t, m.View().Content, "theme: dark")
	})

	t.Run("respects explicit ThemeSet option", func(t *testing.T) {
		drac, ok := theme.Get("dracula")
		require.True(t, ok)
		m := ready(fixtureRoot(), model.Options{Theme: drac, ThemeSet: true})
		tm, _ := m.Update(lightBG)
		m = tm.(model.Model)
		assert.Contains(t, m.View().Content, "theme: dracula")
	})

	t.Run("manual theme selection locks out late BackgroundColorMsg", func(t *testing.T) {
		m := ready(fixtureRoot(), model.Options{})
		tm, _ := m.Update(key("t")) // open theme picker (cursor on dark)
		m = tm.(model.Model)
		tm, _ = m.Update(key("j")) // preview dracula
		m = tm.(model.Model)
		tm, _ = m.Update(key("enter")) // confirm dracula
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "theme: dracula")

		tm, _ = m.Update(lightBG)
		m = tm.(model.Model)
		assert.Contains(t, m.View().Content, "theme: dracula")
	})

	t.Run("BackgroundColorMsg before WindowSizeMsg applies light theme", func(t *testing.T) {
		m := model.New(fixtureRoot(), model.Options{})
		tm, _ := m.Update(lightBG)
		m = tm.(model.Model)
		tm, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		m = tm.(model.Model)
		assert.Contains(t, m.View().Content, "theme: light")
	})
}

func TestModel_ThemePickerModal(t *testing.T) {
	names := theme.Names()
	require.GreaterOrEqual(t, len(names), 2)

	m := ready(fixtureRoot(), model.Options{})
	// Footer advertises the 't: theme' shortcut in normal modes.
	assert.Contains(t, m.View().Content, "t: theme")

	// Select deploy and set a flag value so we verify theme selection preserves state.
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, fixtureRoot(), "deploy")})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "t: theme")
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	// While editing a flag, 't' and '?' must type literally instead of opening modals.
	for _, r := range "t?" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts")
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	require.Contains(t, m.View().Content, "-n 't?'")

	// Capital 'T' does nothing (no longer bound).
	tm, _ = m.Update(key("T"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "theme: dark")
	assert.NotContains(t, m.View().Content, "Select Theme")

	// Press 't' to open the Theme Picker modal; lists registered themes & previews live on scroll.
	tm, _ = m.Update(key("t"))
	m = tm.(model.Model)
	view := m.View().Content
	assert.Contains(t, view, "Select Theme")
	assert.Contains(t, view, "Enter: select theme")
	for _, name := range names {
		assert.Contains(t, view, name)
	}

	// Scroll down to dracula (live preview updates header immediately) then cancel with Esc -> restores dark.
	tm, _ = m.Update(key("j"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "theme: dracula")
	assert.Contains(t, m.View().Content, "-n 't?'", "live preview must preserve entered flag values")

	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.Contains(t, m.View().Content, "theme: dark", "Esc must cancel preview and restore prior theme")

	// Reopen, jump to bottom ('G') and cancel with 'q' (must NOT quit) and 't' -> restores dark.
	for _, cancelKey := range []string{"q", "t"} {
		tm, _ = m.Update(key("t"))
		m = tm.(model.Model)
		tm, _ = m.Update(key("G"))
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "theme: "+names[len(names)-1])
		tm, cmd := m.Update(key(cancelKey))
		m = tm.(model.Model)
		assert.Nil(t, cmd, "%q inside theme picker must cancel, not quit", cancelKey)
		assert.NotContains(t, m.View().Content, "Select Theme")
		assert.Contains(t, m.View().Content, "theme: dark")
	}

	// Reopen, preview light, and confirm with Enter -> keeps light theme.
	tm, _ = m.Update(key("t"))
	m = tm.(model.Model)
	lightIdx := 0
	for i, n := range names {
		if n == "light" {
			lightIdx = i
			break
		}
	}
	for range lightIdx {
		tm, _ = m.Update(key("j"))
		m = tm.(model.Model)
	}
	// Check light-theme background fill inside the open modal (no unstyled reset gaps on content rows).
	for _, ln := range strings.Split(m.View().Content, "\n") {
		if strings.Contains(ln, "Default dark theme") {
			assert.Contains(t, ln, "48;5;231", "theme picker row padding must carry light theme background")
		}
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.Contains(t, m.View().Content, "theme: light")

	// While in flag '/' search, 't' and '?' type into the search box instead of opening modals.
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "t?" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts")
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)

	// While in tree '/' search, 't' and '?' type into the search box instead of opening modals.
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}) // back to Tree
	m = tm.(model.Model)
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("t"))
	m = tm.(model.Model)
	tm, _ = m.Update(key("?"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts")

	// Narrow (40x20) and hard-minimum (30x11) bounds check with theme picker open.
	for _, sz := range [][2]int{{40, 20}, {30, 11}} {
		bm := model.New(fixtureRoot(), model.Options{})
		btm, _ := bm.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		bm = btm.(model.Model)
		btm, _ = bm.Update(key("t"))
		bm = btm.(model.Model)
		out := bm.View().Content
		assert.Contains(t, out, "Select Theme")
		lines := strings.Split(out, "\n")
		assert.Equal(t, sz[1], len(lines))
		for i, ln := range lines {
			assert.LessOrEqual(t, lipgloss.Width(ln), sz[0], "line %d exceeds %d cols", i, sz[0])
		}
	}
}

func TestModel_HeaderBarFallbacks(t *testing.T) {
	t.Run("narrow terminal falls back to short ?: help indicator", func(t *testing.T) {
		m := model.New(fixtureRoot(), model.Options{BinaryName: "my-long-cli-tool"})
		tm, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
		m = tm.(model.Model)
		header := strings.Split(m.View().Content, "\n")[0]
		assert.Contains(t, header, "?: help")
		assert.NotContains(t, header, "theme:")
		assert.LessOrEqual(t, lipgloss.Width(header), 40)
	})

	t.Run("very long binary name omits right metadata without overflowing", func(t *testing.T) {
		m := model.New(fixtureRoot(), model.Options{BinaryName: "extremely-long-enterprise-cli-binary"})
		tm, _ := m.Update(tea.WindowSizeMsg{Width: 36, Height: 20})
		m = tm.(model.Model)
		header := strings.Split(m.View().Content, "\n")[0]
		assert.NotContains(t, header, "?: help")
		assert.LessOrEqual(t, lipgloss.Width(header), 36)
	})

	t.Run("unnamed custom theme omits theme label and keeps ?: help", func(t *testing.T) {
		unnamed := theme.Default()
		unnamed.Name = ""
		m := ready(fixtureRoot(), model.Options{Theme: unnamed, ThemeSet: true})
		header := strings.Split(m.View().Content, "\n")[0]
		assert.NotContains(t, header, "theme:")
		assert.Contains(t, header, "?: help")
	})
}

func TestModel_HelpModal_ToggleScrollThemeAndBounds(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})

	// '?' opens the Keyboard Shortcuts overlay.
	tm, _ := m.Update(key("?"))
	m = tm.(model.Model)
	view := m.View().Content
	assert.Contains(t, view, "Keyboard Shortcuts")
	assert.Contains(t, view, "Commands Tree")
	assert.Contains(t, view, "Flags & Arguments")
	assert.Contains(t, view, "?/Esc/Enter/q: close help")

	// Resize to a short 80x16 terminal while help is open so content overflows
	// vertically, then verify G scrolls down to Command Bar and g returns to Global.
	tm, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	m = tm.(model.Model)
	topView := m.View().Content
	assert.Contains(t, topView, "Global")
	assert.NotContains(t, topView, "Command Bar", "short help viewport should require scrolling to see Command Bar")

	tm, _ = m.Update(key("G"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Command Bar", "G must scroll help modal to bottom")

	tm, _ = m.Update(key("g"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Global", "g must scroll help modal back to top")

	// Additional scroll keys work while help is open.
	for _, k := range []string{"j", "d", "k", "u"} {
		tm, _ = m.Update(key(k))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = tm.(model.Model)

	// Verify trailing cells to the right of text inside the help modal keep the
	// active theme's background color uninterrupted (no mid-line background reset
	// \x1b[49m or \x1b[m before the modal's right border).
	lightM := ready(fixtureRoot(), model.Options{Theme: theme.Light(), ThemeSet: true})
	ltm, _ := lightM.Update(key("?"))
	lightM = ltm.(model.Model)
	foundRow := false
	for _, ln := range strings.Split(lightM.View().Content, "\n") {
		if idx := strings.Index(ln, "Move between commands"); idx >= 0 {
			foundRow = true
			assert.Contains(t, ln[:idx], "48;5;231", "help row must activate light background before text")
			tail := ln[idx+len("Move between commands"):]
			// Strip only the final end-of-line reset; nothing inside the row may reset bg.
			tailBody := strings.TrimSuffix(tail, "\x1b[m")
			assert.NotContains(t, tailBody, "\x1b[49m", "trailing modal space must not reset background")
			assert.NotContains(t, tailBody, "\x1b[m", "trailing modal space must not emit full SGR reset")
			assert.NotContains(t, tailBody, "\x1b[0m", "trailing modal space must not emit full SGR reset")
		}
	}
	require.True(t, foundRow, "expected help row in rendered view")

	// 'q' closes help without quitting the application.
	tm, cmd := m.Update(key("q"))
	m = tm.(model.Model)
	assert.Nil(t, cmd, "'q' while help modal is open must close help, not quit")
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts")

	// Reopen and verify Esc, Enter, and '?' each close cleanly.
	for _, closeKey := range []string{"esc", "enter", "?"} {
		tm, _ = m.Update(key("?"))
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "Keyboard Shortcuts")
		tm, _ = m.Update(key(closeKey))
		m = tm.(model.Model)
		assert.NotContains(t, m.View().Content, "Keyboard Shortcuts", "closing with %q failed", closeKey)
	}

	// Ctrl+C still quits even while help modal is open.
	tm, _ = m.Update(key("?"))
	m = tm.(model.Model)
	_, cmd = m.Update(key("ctrl+c"))
	require.NotNil(t, cmd)
	assert.IsType(t, tea.QuitMsg{}, cmd())

	// Bounds checks on narrow (40x20) and hard-minimum (30x11) terminals across opaque + transparent themes.
	termTheme, ok := theme.Get("terminal")
	require.True(t, ok)
	termLightTheme, ok := theme.Get("terminal-light")
	require.True(t, ok)
	for _, tc := range []struct {
		name string
		opts model.Options
		w, h int
	}{
		{"dark 40x20", model.Options{}, 40, 20},
		{"dark 30x11", model.Options{}, 30, 11},
		{"terminal 80x24", model.Options{Theme: termTheme, ThemeSet: true}, 80, 24},
		{"terminal-light 30x11", model.Options{Theme: termLightTheme, ThemeSet: true}, 30, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bm := model.New(fixtureRoot(), tc.opts)
			btm, _ := bm.Update(tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
			bm = btm.(model.Model)
			btm, _ = bm.Update(key("?"))
			bm = btm.(model.Model)
			out := bm.View().Content
			assert.Contains(t, out, "Keyboard Shortcuts")
			lines := strings.Split(out, "\n")
			assert.Equal(t, tc.h, len(lines), "rendered height must equal terminal height")
			for i, ln := range lines {
				assert.LessOrEqual(t, lipgloss.Width(ln), tc.w, "line %d exceeds %d cols", i, tc.w)
			}
		})
	}
}

func clickAt(m model.Model, x, y int) (model.Model, tea.Cmd) {
	tm, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = tm.(model.Model)
	tm, cmd := m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	return tm.(model.Model), cmd
}

func dragSelect(m model.Model, x1, y1, x2, y2 int) (model.Model, tea.Cmd) {
	tm, _ := m.Update(tea.MouseClickMsg{X: x1, Y: y1, Button: tea.MouseLeft})
	m = tm.(model.Model)
	tm, _ = m.Update(tea.MouseMotionMsg{X: x2, Y: y2, Button: tea.MouseLeft})
	m = tm.(model.Model)
	tm, cmd := m.Update(tea.MouseReleaseMsg{X: x2, Y: y2, Button: tea.MouseLeft})
	return tm.(model.Model), cmd
}

func TestModel_MouseModeEnabled(t *testing.T) {
	m := ready(fixtureRoot(), model.Options{})
	assert.Equal(t, tea.MouseModeCellMotion, m.View().MouseMode)
}

func TestModel_MouseClicks_TreeFlagsCopyHeaderAndModals(t *testing.T) {
	// Build a tree with a group ("run" -> "server") plus "deploy" (string + bool flags).
	root := &cobra.Command{Use: "mycli", Short: "My CLI"}
	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy app",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().StringP("name", "n", "", "deployment name")
	deploy.Flags().BoolP("verbose", "v", false, "verbose logging")

	runGroup := &cobra.Command{Use: "run", Short: "Run tasks"}
	runGroup.AddCommand(&cobra.Command{
		Use:   "server",
		Short: "Start server",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	})
	root.AddCommand(deploy, runGroup)

	fakeClip := &mockClipboard{available: true}
	m := ready(root, model.Options{Clipboard: fakeClip})
	// At 120x40: Tree outer X=[0..35], Y=[1..35] (title at Y=2, rows start Y=3).
	// Visible tree rows initially: mycli(Y=3), deploy(Y=4), run(Y=5).

	// 1. Click non-runnable group "run" (Y=5) -> expands "server" at Y=6.
	var cmd tea.Cmd
	m, cmd = clickAt(m, 6, 5)
	if cmd != nil {
		tm, _ := m.Update(cmd())
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "server")

	// 2. Click runnable command "deploy" (Y=4) -> selects deploy and focuses Flags zone.
	m, cmd = clickAt(m, 6, 4)
	if cmd != nil {
		tm, _ := m.Update(cmd())
		m = tm.(model.Model)
	}
	require.Contains(t, m.View().Content, "--name")
	require.Contains(t, m.View().Content, "[Copy]")

	// Find exact screen Y of "--name" and "--verbose" inside the rendered frame.
	findRowY := func(substr string) (y int) {
		for idx, ln := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(ln, substr) {
				return idx
			}
		}
		t.Fatalf("could not find %q in rendered view", substr)
		return -1
	}

	// 3. Single click on boolean "--verbose" toggles it immediately (-v appears).
	verboseY := findRowY("--verbose")
	m, _ = clickAt(m, 50, verboseY)
	assert.Contains(t, m.View().Content, "mycli deploy -v")

	// 4. First click on string "--name" focuses it; second click opens edit mode;
	// typing then clicking outside (Tree) cancels edit and restores empty value.
	nameY := findRowY("--name")
	m, _ = clickAt(m, 50, nameY)
	assert.Contains(t, m.View().Content, "deployment name")
	assert.NotContains(t, m.View().Content, "Enter/Tab: confirm")

	m, _ = clickAt(m, 50, nameY)
	assert.Contains(t, m.View().Content, "Enter/Tab: confirm")
	tm, _ := m.Update(key("x"))
	m = tm.(model.Model)
	// Click inside Tree panel cancels edit cleanly and switches focus to Tree.
	m, _ = clickAt(m, 2, 2)
	assert.NotContains(t, m.View().Content, "-n x")
	assert.NotContains(t, m.View().Content, "Enter/Tab: confirm")

	// 5. Click [Copy] pill on the Command Bar row triggers clipboard copy.
	cmdY := findRowY("[Copy]")
	// [Copy] sits right-aligned inside inner width 118 (X = 113..118).
	m, cmd = clickAt(m, 115, cmdY)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "✓ Copied")
	assert.Equal(t, "mycli deploy -v", fakeClip.written)

	// 6. Click "?: help" in header bar (Y=0, right edge) opens Help modal; clicking outside closes it.
	m, _ = clickAt(m, 116, 0)
	assert.Contains(t, m.View().Content, "Keyboard Shortcuts")
	m, _ = clickAt(m, 0, 0) // outside centered modal
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts")

	// 7. Click "theme: dark" in header bar (Y=0) opens Theme Picker; clicking dracula previews,
	// second click confirms; clicking outside cancels and restores.
	headerPlain := strings.Split(m.View().Content, "\n")[0]
	require.Contains(t, headerPlain, "theme: dark")
	// "theme: dark  ?: help " is 21 cols wide at right edge of 120 -> theme starts at X=99.
	m, _ = clickAt(m, 102, 0)
	require.Contains(t, m.View().Content, "Select Theme")
	draculaY := findRowY("dracula")
	m, _ = clickAt(m, 60, draculaY) // first click previews dracula
	assert.Contains(t, m.View().Content, "theme: dracula")
	assert.Contains(t, m.View().Content, "Select Theme")
	// Click outside modal cancels and restores dark.
	m, _ = clickAt(m, 0, 0)
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.Contains(t, m.View().Content, "theme: dark")

	// Re-open, click dracula twice -> confirms dracula.
	m, _ = clickAt(m, 102, 0)
	draculaY = findRowY("dracula")
	m, _ = clickAt(m, 60, draculaY)
	m, _ = clickAt(m, 60, draculaY)
	assert.NotContains(t, m.View().Content, "Select Theme")
	assert.Contains(t, m.View().Content, "theme: dracula")

	// 8. Clicking a visible tree row while tree '/' search bar is open selects the exact row (no off-by-one).
	m, _ = clickAt(m, 2, 2) // focus Tree
	tm, _ = m.Update(key("/"))
	m = tm.(model.Model)
	for _, r := range "srv" {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	srvY := findRowY("server")
	m, cmd = clickAt(m, 8, srvY)
	if cmd != nil {
		tm, _ = m.Update(cmd())
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "mycli run server")
}

func TestModel_MouseWheel_ScrollsHoveredPanelAndModals(t *testing.T) {
	root := &cobra.Command{Use: "mycli", Short: "My CLI"}
	longDesc := strings.Repeat("Detailed documentation line for scrolling.\n", 30)
	cmd := &cobra.Command{
		Use:   "big",
		Short: "Big command",
		Long:  longDesc,
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	for i := range 25 {
		cmd.Flags().String(fmt.Sprintf("flag-%02d", i), "", "flag description")
	}
	root.AddCommand(cmd)
	for i := range 25 {
		root.AddCommand(&cobra.Command{
			Use:  fmt.Sprintf("sub-%02d", i),
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		})
	}

	m := model.New(root, model.Options{})
	// Mouse events before WindowSizeMsg must be safely ignored.
	tm, _ := m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	tm, _ = m.Update(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseRight})
	m = tm.(model.Model)

	// Size to 80x20 so Tree, Desc, and Flags all overflow vertically.
	tm, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	m = tm.(model.Model)
	tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "big")})
	m = tm.(model.Model)

	// Wheel down over Tree (X=5, Y=5) scrolls tree rows without changing selected command.
	beforeTree := m.View().Content
	tm, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	assert.NotEqual(t, beforeTree, m.View().Content, "wheel over Tree must scroll tree list")
	assert.Contains(t, m.View().Content, "mycli big", "wheel scroll must not switch command")

	// Wheel down over Flags (bottom-right panel, X=40, Y=13) scrolls flags list.
	beforeFlags := m.View().Content
	tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 13, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	assert.NotEqual(t, beforeFlags, m.View().Content, "wheel over Flags must scroll flag list")

	// Wheel over Command Bar (Y=17) scrolls long command horizontally.
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	for _, r := range strings.Repeat("a", 80) {
		tm, _ = m.Update(key(string(r)))
		m = tm.(model.Model)
	}
	tm, _ = m.Update(key("enter"))
	m = tm.(model.Model)
	tm, _ = m.Update(tea.MouseWheelMsg{X: 20, Y: 17, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "<", "wheel over overflowed Command Bar must scroll right showing '<'")
	tm, _ = m.Update(tea.MouseWheelMsg{X: 20, Y: 17, Button: tea.MouseWheelUp})
	m = tm.(model.Model)

	// Wheel inside Help modal scrolls help content.
	tm, _ = m.Update(key("?"))
	m = tm.(model.Model)
	for range 15 {
		tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 10, Button: tea.MouseWheelDown})
		m = tm.(model.Model)
	}
	assert.Contains(t, m.View().Content, "Mouse", "wheel inside Help modal must scroll to bottom Mouse section")
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)

	// Wheel inside Theme Picker previews themes live.
	tm, _ = m.Update(key("t"))
	m = tm.(model.Model)
	tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 10, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "theme: dracula")
	tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 10, Button: tea.MouseWheelUp})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "theme: dark")
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)

	// Wheel up over Tree and Flags restores scroll position; wheel Left/Right over Command Bar scrolls horizontally.
	tm, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelUp})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "v mycli", "wheel up over Tree must scroll back to top")

	tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 13, Button: tea.MouseWheelUp})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "--flag-00")

	tm, _ = m.Update(tea.MouseWheelMsg{X: 20, Y: 17, Button: tea.MouseWheelRight})
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "<", "wheel right over overflowed Command Bar must scroll right")
	tm, _ = m.Update(tea.MouseWheelMsg{X: 20, Y: 17, Button: tea.MouseWheelLeft})
	m = tm.(model.Model)

	// Click Description panel focuses ZoneDesc and wheel over Description scrolls long description text.
	m, _ = clickAt(m, 40, 3)
	assert.Contains(t, m.View().Content, "↑/↓: scroll", "clicking Description panel must focus ZoneDesc")
	// Switch to Tree, highlight "big" so Description shows the 30-line Long doc, then wheel down over Description.
	m, _ = clickAt(m, 5, 4)
	m, _ = clickAt(m, 40, 3)
	descBefore := m.View().Content
	tm, _ = m.Update(tea.MouseWheelMsg{X: 40, Y: 4, Button: tea.MouseWheelDown})
	m = tm.(model.Model)
	assert.NotEqual(t, descBefore, m.View().Content, "wheel over Description panel must scroll viewport")
}

func TestModel_MouseEdges_ScrollbarSearchCountEditAndSmallTerminals(t *testing.T) {
	root := &cobra.Command{Use: "my-long-cli", Short: "Long CLI"}
	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy service",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	cmd.Flags().StringP("name", "n", "", "service name")
	cmd.Flags().CountP("verbosity", "v", "verbosity count")
	cmd.Flags().Bool("dry-run", false, "dry run")
	for i := range 20 {
		cmd.Flags().Bool(fmt.Sprintf("extra-%02d", i), false, "extra bool")
	}
	root.AddCommand(cmd)
	for i := range 25 {
		root.AddCommand(&cobra.Command{
			Use:  fmt.Sprintf("cmd-%02d", i),
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		})
	}

	findRowY := func(tb *testing.T, m model.Model, substr string) int {
		tb.Helper()
		for idx, ln := range strings.Split(m.View().Content, "\n") {
			if strings.Contains(ansi.Strip(ln), substr) {
				return idx
			}
		}
		tb.Fatalf("could not find %q in rendered view", substr)
		return -1
	}

	t.Run("scrollbar column clicks do not select tree rows or toggle flags", func(t *testing.T) {
		m := model.New(root, model.Options{})
		tm, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
		m = tm.(model.Model)
		tm, _ = m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
		m = tm.(model.Model)

		// At 80x20: Tree outerW = int(80*0.30) = 24 -> inner cols 1..22, scrollbar at X=22, right border at X=23.
		cmdRowY := findRowY(t, m, "cmd-00")
		var c tea.Cmd
		m, c = clickAt(m, 22, cmdRowY)
		assert.Nil(t, c, "clicking Tree scrollbar column must not select row")
		assert.Contains(t, m.View().Content, "my-long-cli deploy")

		// Flags panel right border is X=79, scrollbar is X=78.
		dryY := findRowY(t, m, "--dry-run")
		m, _ = clickAt(m, 78, dryY)
		assert.NotContains(t, m.View().Content, "my-long-cli deploy --dry-run", "clicking Flags scrollbar column must not toggle bool")
	})

	t.Run("flag search bar clicks, count flag clicks, and edit same-row vs click-away restore", func(t *testing.T) {
		m := ready(root, model.Options{})
		tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
		m = tm.(model.Model)

		// Set --name to "prod" first, then re-open edit, type "X", click same row (stays editing),
		// then click outside to Tree (cancels edit and restores "prod").
		nameY := findRowY(t, m, "--name")
		m, _ = clickAt(m, 50, nameY)
		m, _ = clickAt(m, 50, nameY) // 2nd click enters edit
		for _, r := range "prod" {
			tm, _ = m.Update(key(string(r)))
			m = tm.(model.Model)
		}
		tm, _ = m.Update(key("enter"))
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "-n prod")

		// Re-enter edit, type extra text, click same row -> remains in edit mode.
		m, _ = clickAt(m, 50, nameY)
		require.Contains(t, m.View().Content, "Enter/Tab: confirm")
		tm, _ = m.Update(key("X"))
		m = tm.(model.Model)
		m, _ = clickAt(m, 50, nameY)
		assert.Contains(t, m.View().Content, "Enter/Tab: confirm", "clicking the active edit row must stay in edit mode")

		// Click away to Tree -> cancels edit and restores prior value "prod".
		m, _ = clickAt(m, 2, 2)
		assert.NotContains(t, m.View().Content, "Enter/Tab: confirm")
		assert.Contains(t, m.View().Content, "-n prod")
		assert.NotContains(t, m.View().Content, "-n prodX")

		// Count flag (--verbosity): 1st click focuses (does not toggle/increment), 2nd click starts edit.
		verbY := findRowY(t, m, "--verbosity")
		m, _ = clickAt(m, 50, verbY)
		assert.NotContains(t, m.View().Content, " -v")
		assert.NotContains(t, m.View().Content, "Enter/Tab: confirm")
		m, _ = clickAt(m, 50, verbY)
		assert.Contains(t, m.View().Content, "Enter/Tab: confirm")
		tm, _ = m.Update(key("esc"))
		m = tm.(model.Model)

		// Open Flags '/' search, filter to "dry", click search bar (stays searching),
		// then click --dry-run row while search bar is open (toggles exact row, no off-by-one).
		tm, _ = m.Update(key("/"))
		m = tm.(model.Model)
		for _, r := range "dry" {
			tm, _ = m.Update(key(string(r)))
			m = tm.(model.Model)
		}
		searchBarY := findRowY(t, m, "/ dry")
		m, _ = clickAt(m, 50, searchBarY)
		assert.Contains(t, m.View().Content, "Enter: apply search", "clicking search bar itself must stay in search mode")

		dryY := findRowY(t, m, "[ ]")
		m, _ = clickAt(m, 50, dryY)
		assert.Contains(t, m.View().Content, "my-long-cli deploy --dry-run", "clicking filtered bool row while flag search bar is open must toggle it")
		assert.NotContains(t, m.View().Content, "Enter: apply search")

		// Open Flags '/' search again and click outside Flags (into Tree) -> blurs flag search.
		tm, _ = m.Update(key("/"))
		m = tm.(model.Model)
		require.Contains(t, m.View().Content, "Enter: apply search")
		m, _ = clickAt(m, 2, 2)
		assert.NotContains(t, m.View().Content, "Enter: apply search")
	})

	t.Run("small terminals 40x20 and 30x11 keep Copy pill, tree click, and narrow header working", func(t *testing.T) {
		for _, sz := range [][2]int{{40, 20}, {30, 11}} {
			clip := &mockClipboard{available: true}
			m := model.New(root, model.Options{Clipboard: clip})
			tm, _ := m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			m = tm.(model.Model)

			// Click first child command ("cmd-00") in tree: header(0), top border(1), title(2), root(3), cmd-00(4).
			var c tea.Cmd
			m, c = clickAt(m, 3, 4)
			if c != nil {
				tm, _ = m.Update(c())
				m = tm.(model.Model)
			}
			require.Contains(t, m.View().Content, "[Copy]")

			// Verify every rendered line fits within terminal width.
			for i, ln := range strings.Split(m.View().Content, "\n") {
				assert.LessOrEqual(t, lipgloss.Width(ln), sz[0], "%dx%d line %d exceeds width", sz[0], sz[1], i)
			}

			// Click [Copy] at right edge of Command Bar inner row.
			cmdY := findRowY(t, m, "[Copy]")
			m, c = clickAt(m, sz[0]-3, cmdY)
			require.NotNil(t, c)
			tm, _ = m.Update(c())
			m = tm.(model.Model)
			assert.Equal(t, "my-long-cli cmd-00", clip.written)

			// At 40x20 with "my-long-cli" (pill=21 cols), "theme: dark" is hidden and only "?: help " is shown.
			if sz[0] == 40 {
				header := strings.Split(m.View().Content, "\n")[0]
				assert.NotContains(t, header, "theme:")
				assert.Contains(t, header, "?: help")
				// Clicking where theme would have been does NOT open Theme Picker.
				m, _ = clickAt(m, 25, 0)
				assert.NotContains(t, m.View().Content, "Select Theme")
				// Clicking "?: help" opens Help modal.
				m, _ = clickAt(m, 36, 0)
				assert.Contains(t, m.View().Content, "Keyboard Shortcuts")
			}
		}
	})
}

func TestModel_MouseDragSelection_AllPanelsHelpModalClampAndCopy(t *testing.T) {
	root := &cobra.Command{Use: "mycli", Short: "My CLI"}
	deploy := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy service cleanly",
		Long:  "Deploy service cleanly to target environment.\nSecond line of documentation.",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().BoolP("verbose", "v", false, "enable verbose output")
	deploy.Flags().StringP("name", "n", "", "deployment name")
	root.AddCommand(deploy)

	findPos := func(tb *testing.T, m model.Model, substr string) (x, y int) {
		tb.Helper()
		for row, ln := range strings.Split(m.View().Content, "\n") {
			plain := ansi.Strip(ln)
			if col := strings.Index(plain, substr); col >= 0 {
				return lipgloss.Width(plain[:col]), row
			}
		}
		tb.Fatalf("could not find %q in rendered view", substr)
		return -1, -1
	}

	clip := &mockClipboard{available: true}
	m := ready(root, model.Options{Clipboard: clip})
	tm, _ := m.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
	m = tm.(model.Model)
	// Switch focus to Tree so Description shows command Long doc (two lines).
	m, _ = clickAt(m, 2, 2)

	// 1. Drag across Description panel and deliberately overshoot right/bottom borders:
	// selection must clamp strictly inside Description (zero border chars, zero Flags text).
	x, y := findPos(t, m, "Deploy service")
	var cmd tea.Cmd
	m, cmd = dragSelect(m, x, y, 119, 39)
	require.NotNil(t, cmd)
	tm, oscCmd := m.Update(cmd())
	m = tm.(model.Model)
	require.NotNil(t, oscCmd, "selection copy should also emit OSC 52")
	assert.Contains(t, clip.written, "Deploy service cleanly to target environment.")
	assert.Contains(t, clip.written, "Second line of documentation.")
	assert.NotContains(t, clip.written, "│", "clamped selection must never include panel borders")
	assert.NotContains(t, clip.written, "--verbose", "clamped selection must never bleed into Flags panel")
	assert.Contains(t, m.View().Content, "✓ Selection copied")

	// Esc clears selection highlight & notice without changing focus.
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "✓ Selection copied")

	// 2. Drag backward (right-to-left) across boolean flag "--verbose" in Flags panel:
	// must highlight & copy "--verbose" WITHOUT toggling the bool flag!
	clip.written = ""
	vx, vy := findPos(t, m, "--verbose")
	m, cmd = dragSelect(m, vx+len("--verbose")-1, vy, vx, vy)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Equal(t, "--verbose", clip.written)
	assert.NotContains(t, m.View().Content, "mycli deploy -v", "dragging across a bool flag must NOT toggle it")

	// 3. Drag across Command Bar past [Copy] pill: must clamp before [Copy] and copy only command text.
	clip.written = ""
	cx, cy := findPos(t, m, "> mycli deploy")
	m, cmd = dragSelect(m, cx+2, cy, 118, cy)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Equal(t, "mycli deploy", clip.written)
	assert.NotContains(t, clip.written, "[Copy]")

	// 4. Drag across Tree panel: highlights & copies "deploy" without jumping focus to Flags.
	clip.written = ""
	tx, ty := findPos(t, m, "deploy *")
	m, cmd = dragSelect(m, tx, ty, tx+len("deploy")-1, ty)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Equal(t, "deploy", clip.written)

	// 5. Drag inside '?' Help modal: copies shortcut text without modal borders;
	// first Esc clears selection (keeping Help modal open), second Esc closes Help modal.
	clip.written = ""
	tm, _ = m.Update(key("?"))
	m = tm.(model.Model)
	hx, hy := findPos(t, m, "Move between commands")
	m, cmd = dragSelect(m, hx, hy, hx+len("Move between commands")-1, hy)
	require.NotNil(t, cmd)
	tm, _ = m.Update(cmd())
	m = tm.(model.Model)
	assert.Equal(t, "Move between commands", clip.written)
	assert.NotContains(t, clip.written, "│")

	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.Contains(t, m.View().Content, "Keyboard Shortcuts", "first Esc clears selection and keeps Help open")
	assert.NotContains(t, m.View().Content, "✓ Selection copied")
	tm, _ = m.Update(key("esc"))
	m = tm.(model.Model)
	assert.NotContains(t, m.View().Content, "Keyboard Shortcuts", "second Esc closes Help modal")

	// 6. Drag across blank empty whitespace inside Tree panel: copies nothing.
	clip.written = ""
	_, cmd = dragSelect(m, 5, 25, 20, 26)
	assert.Nil(t, cmd, "whitespace-only selection must not copy")
	assert.Empty(t, clip.written)

	// 7. Unavailable clipboard falls back directly to OSC 52 with honest notice.
	noClip := &mockClipboard{available: false}
	m2 := ready(root, model.Options{Clipboard: noClip})
	tm, _ = m2.Update(tree.CommandSelectedMsg{Node: findNode(t, root, "deploy")})
	m2 = tm.(model.Model)
	cx2, cy2 := findPos(t, m2, "> mycli deploy")
	m2, cmd = dragSelect(m2, cx2+2, cy2, cx2+2+len("mycli deploy")-1, cy2)
	require.NotNil(t, cmd)
	assert.Contains(t, m2.View().Content, "Selection sent (OSC 52)")
}
