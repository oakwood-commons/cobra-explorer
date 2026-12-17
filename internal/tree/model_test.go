package tree_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oakwood-commons/cobra-explorer/internal/theme"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// navRoot builds a small tree: root → [a → [a1, a2], b(runnable)].
func navRoot() *tree.CommandNode {
	root := &cobra.Command{Use: "root"}
	a := &cobra.Command{Use: "a", Short: "group a"}
	a1 := &cobra.Command{Use: "a1", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	a2 := &cobra.Command{Use: "a2", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	a.AddCommand(a1, a2)
	b := &cobra.Command{Use: "b", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	root.AddCommand(a, b)
	return tree.BuildTree(root, tree.BuildOptions{})
}

func keyMsg(s string) tea.KeyPressMsg {
	r := []rune(s)
	return tea.KeyPressMsg{Code: r[0], Text: s}
}

func TestModel_InitialState(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "root", m.Cursor().Name)
	// Root is expanded by default → root + a + b visible.
	assert.Equal(t, 3, m.TotalCount())
	assert.Equal(t, 0, m.ScrollOffset())
}

func TestModel_MoveDownUp(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())

	m, _ = m.Update(keyMsg("j"))
	assert.Equal(t, "a", m.Cursor().Name)

	m, _ = m.Update(keyMsg("j"))
	assert.Equal(t, "b", m.Cursor().Name)

	// Can't move past the end.
	m, _ = m.Update(keyMsg("j"))
	assert.Equal(t, "b", m.Cursor().Name)

	m, _ = m.Update(keyMsg("k"))
	assert.Equal(t, "a", m.Cursor().Name)
}

func TestModel_ExpandCollapse(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())

	// Move to 'a' and expand it (right/l descends to first child).
	m, _ = m.Update(keyMsg("j"))
	assert.Equal(t, "a", m.Cursor().Name)

	m, _ = m.Update(keyMsg("l"))
	assert.Equal(t, "a1", m.Cursor().Name)
	// Now a1, a2 also visible: root, a, a1, a2, b.
	assert.Equal(t, 5, m.TotalCount())

	// Left/h from a1 ascends back to parent 'a'.
	m, _ = m.Update(keyMsg("h"))
	assert.Equal(t, "a", m.Cursor().Name)

	// Left/h again collapses 'a'.
	m, _ = m.Update(keyMsg("h"))
	assert.Equal(t, 3, m.TotalCount())
}

func TestModel_HomeEnd(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Equal(t, "b", m.Cursor().Name)

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	assert.Equal(t, "root", m.Cursor().Name)
	assert.Equal(t, 0, m.ScrollOffset())
}

func TestModel_EnterOnRunnableEmitsSelected(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	// Navigate to 'b' (runnable).
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	require.Equal(t, "b", m.Cursor().Name)

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	require.NotNil(t, cmd)
	msg := cmd()
	selected, ok := msg.(tree.CommandSelectedMsg)
	require.True(t, ok, "expected CommandSelectedMsg, got %T", msg)
	assert.Equal(t, "b", selected.Node.Name)
}

func TestModel_EnterOnGroupExpands(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	m, _ = m.Update(keyMsg("j")) // 'a', a non-runnable group
	require.Equal(t, "a", m.Cursor().Name)

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	// Should expand and descend rather than emit CommandSelectedMsg.
	require.NotNil(t, cmd)
	msg := cmd()
	_, isSelected := msg.(tree.CommandSelectedMsg)
	assert.False(t, isSelected)
	assert.Equal(t, "a1", m.Cursor().Name)
}

func TestModel_MoveEmitsHighlight(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	_, cmd := m.Update(keyMsg("j"))
	require.NotNil(t, cmd)
	msg := cmd()
	hl, ok := msg.(tree.CommandHighlightedMsg)
	require.True(t, ok)
	assert.Equal(t, "a", hl.Node.Name)
}

func TestModel_SetFocused(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	m = m.SetFocused(true)
	// View should render without panic when focused.
	m = m.SetSize(40, 10)
	assert.NotEmpty(t, m.View())
}

func TestModel_SetSizeAndView(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	m = m.SetSize(30, 5)
	assert.Equal(t, 5, m.Height())
	assert.NotEmpty(t, m.View())

	// Zero height renders empty.
	m = m.SetSize(30, 0)
	assert.Equal(t, "", m.View())
}

func TestModel_SelectNodeExpandsAncestors(t *testing.T) {
	root := navRoot()
	// Find a2 deep in the tree.
	var a2 *tree.CommandNode
	for _, ch := range root.Children {
		if ch.Name == "a" {
			for _, gc := range ch.Children {
				if gc.Name == "a2" {
					a2 = gc
				}
			}
		}
	}
	require.NotNil(t, a2)

	m := tree.NewModel(root, theme.Default())
	m = m.SetSize(40, 10)
	m = m.SelectNode(a2)
	assert.Equal(t, "a2", m.Cursor().Name)
	// Ancestor 'a' expanded → all 5 nodes visible.
	assert.Equal(t, 5, m.TotalCount())
}

func TestModel_ScrollWithSmallViewport(t *testing.T) {
	m := tree.NewModel(navRoot(), theme.Default())
	m = m.SetSize(40, 2) // only 2 rows visible

	// Move to end; scroll should follow the cursor.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	assert.Equal(t, "b", m.Cursor().Name)
	assert.Greater(t, m.ScrollOffset(), 0)
}

func searchTreeRoot() *tree.CommandNode {
	root := &cobra.Command{Use: "mycli", Short: "Root CLI"}
	run := &cobra.Command{Use: "run", Short: "Run workloads"}
	srv := &cobra.Command{
		Use:     "server",
		Aliases: []string{"srv", "http"},
		Short:   "Start HTTP API daemon",
		RunE:    func(_ *cobra.Command, _ []string) error { return nil },
	}
	wrk := &cobra.Command{
		Use:   "worker",
		Short: "Process background jobs",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	run.AddCommand(srv, wrk)
	cfg := &cobra.Command{Use: "config", Short: "Manage settings"}
	show := &cobra.Command{
		Use:   "show",
		Short: "Print active settings",
		RunE:  func(_ *cobra.Command, _ []string) error { return nil },
	}
	cfg.AddCommand(show)
	root.AddCommand(run, cfg)
	return tree.BuildTree(root, tree.BuildOptions{})
}

func typeTreeSearch(m tree.Model, s string) tree.Model {
	for _, r := range s {
		m, _ = m.Update(keyMsg(string(r)))
	}
	return m
}

func TestModel_FuzzySearchAndKeepFilterOnEnter(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	// Initially only root, run, config are visible (children collapsed).
	require.Equal(t, 3, m.TotalCount())

	// Press '/' to enter search mode and type "srv" (matches server via alias & fuzzy name).
	m, _ = m.Update(keyMsg("/"))
	assert.True(t, m.IsSearching())
	assert.Equal(t, 9, m.ListHeight(), "search bar reserves 1 row")

	m = typeTreeSearch(m, "srv")
	assert.Equal(t, "srv", m.Query())
	assert.True(t, m.HasFilter())
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "server", m.Cursor().Name, "auto-expanded match should be focused")
	// Ancestors (mycli -> run -> server) visible, non-matching branches hidden.
	assert.Equal(t, 3, m.TotalCount())

	// Enter commits search mode while keeping filter active and emits CommandSelectedMsg.
	var cmd tea.Cmd
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, m.IsSearching())
	assert.True(t, m.HasFilter(), "Enter must keep tree filter active until Esc")
	assert.Equal(t, "srv", m.Query())
	require.NotNil(t, cmd)
	sel, ok := cmd().(tree.CommandSelectedMsg)
	require.True(t, ok)
	assert.Equal(t, "server", sel.Node.Name)

	// Pressing Esc in tree clears the active filter while keeping cursor on "server".
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.HasFilter())
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "server", m.Cursor().Name)
	assert.Greater(t, m.TotalCount(), 3)
}

func TestModel_SearchMatchesShortAndPath(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "background")
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "worker", m.Cursor().Name, "should match Short description")

	// Paste works while searching.
	m, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m, _ = m.Update(tea.PasteMsg{Content: "cfg show"})
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "show", m.Cursor().Name, "should match subcommand path")
}

func TestModel_SearchEscCancelsAndRestoresPreSearchState(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	// Cobra sorts children alphabetically (config, run): 1 step reaches "config".
	m, _ = m.Update(keyMsg("j"))
	require.Equal(t, "config", m.Cursor().Name)
	origCount := m.TotalCount()

	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "worker")
	require.Equal(t, "worker", m.Cursor().Name)

	// Esc while searching cancels and restores pre-search cursor & expanded state.
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.False(t, m.IsSearching())
	assert.False(t, m.HasFilter())
	assert.Equal(t, "config", m.Cursor().Name)
	assert.Equal(t, origCount, m.TotalCount())
}

func TestModel_SearchZeroMatchesSafe(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "zzzznotfound")

	assert.Equal(t, 0, m.TotalCount())
	assert.Nil(t, m.Cursor())
	assert.Contains(t, m.View(), "No matching commands")

	// Navigation and Enter with zero matches must not panic.
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Nil(t, cmd)
	m, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd)
	m, cmd = m.Update(keyMsg("j"))
	assert.Nil(t, cmd)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.NotNil(t, m.Cursor())
}

func TestModel_SearchBackspaceToEmptyKeepsDeepCursorVisible(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	// "run" starts collapsed, so "server" is initially hidden.
	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "srv")
	require.NotNil(t, m.Cursor())
	require.Equal(t, "server", m.Cursor().Name)

	// Backspace all 3 characters back to empty query while still searching.
	for range 3 {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	assert.Equal(t, "", m.Query())
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "server", m.Cursor().Name)
	// Cursor's ancestors must remain expanded so cursor is actually in View().
	assert.Contains(t, m.View(), "server")
}

func TestModel_SearchProseRequiresSubstringAndSingleTokenDoesNotMatchDescendants(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	// Scattered letters "pbg" exist in "Process background jobs" but must not match Short prose.
	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "pbg")
	assert.Equal(t, 0, m.TotalCount(), "scattered subsequence must not match Short prose")

	// Single-token "run" matches "run" directly without treating its children as direct matches.
	m, _ = m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m = typeTreeSearch(m, "run")
	require.NotNil(t, m.Cursor())
	assert.Equal(t, "run", m.Cursor().Name)
	// Only root -> run should appear (not unrelated children server/worker).
	assert.Equal(t, 2, m.TotalCount())
}

func TestModel_SetTheme(t *testing.T) {
	m := tree.NewModel(searchTreeRoot(), theme.Default()).SetSize(40, 10)
	darkView := m.View()
	darkSearch := m.SearchView(40)

	m = m.SetTheme(theme.Light())
	assert.NotEqual(t, darkView, m.View(), "SetTheme must re-render tree rows in the new theme")
	assert.NotEqual(t, darkSearch, m.SearchView(40), "SetTheme must re-theme the inline search input")
}

func TestModel_ScrollByClickRowAndBlurSearch(t *testing.T) {
	// Build a tree with a group ("run" -> "server", "worker"), a runnable parent
	// ("parent" -> "child"), and extra siblings to force scrolling on a tiny viewport.
	root := &cobra.Command{Use: "demo"}
	runGroup := &cobra.Command{Use: "run", Short: "Run tasks"}
	runGroup.AddCommand(
		&cobra.Command{Use: "server", RunE: func(_ *cobra.Command, _ []string) error { return nil }},
		&cobra.Command{Use: "worker", RunE: func(_ *cobra.Command, _ []string) error { return nil }},
	)
	runnableParent := &cobra.Command{
		Use:  "parent",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	runnableParent.AddCommand(&cobra.Command{Use: "child", RunE: func(_ *cobra.Command, _ []string) error { return nil }})
	root.AddCommand(
		runnableParent,
		runGroup,
		&cobra.Command{Use: "status", RunE: func(_ *cobra.Command, _ []string) error { return nil }},
		&cobra.Command{Use: "version", RunE: func(_ *cobra.Command, _ []string) error { return nil }},
	)

	node := tree.BuildTree(root, tree.BuildOptions{})
	m := tree.NewModel(node, theme.Default()).SetSize(40, 3)

	// ScrollBy shifts viewport without moving cursor and clamps cleanly.
	assert.Equal(t, "demo", m.Cursor().Name)
	m = m.ScrollBy(2)
	assert.Equal(t, 2, m.ScrollOffset())
	assert.Equal(t, "demo", m.Cursor().Name, "ScrollBy must not change cursor")
	m = m.ScrollBy(50)
	assert.Equal(t, m.TotalCount()-3, m.ScrollOffset())
	m = m.ScrollBy(-50)
	assert.Equal(t, 0, m.ScrollOffset())

	// Expand viewport to see all rows: demo(0), parent(1), run(2), status(3), version(4).
	m = m.SetSize(40, 10)

	// Click non-runnable group "run" (row 2): toggles expand and emits CommandHighlightedMsg.
	m, cmd := m.ClickRow(2, 5)
	require.NotNil(t, cmd)
	hl, ok := cmd().(tree.CommandHighlightedMsg)
	require.True(t, ok, "clicking a group must emit CommandHighlightedMsg")
	assert.Equal(t, "run", hl.Node.Name)
	assert.Contains(t, m.View(), "server", "clicking collapsed group must expand its children")

	// Click runnable leaf "server" (row 3 after expansion): emits CommandSelectedMsg.
	m, cmd = m.ClickRow(3, 8)
	require.NotNil(t, cmd)
	sel, ok := cmd().(tree.CommandSelectedMsg)
	require.True(t, ok, "clicking a runnable leaf must emit CommandSelectedMsg")
	assert.Equal(t, "server", sel.Node.Name)

	// Click runnable parent "parent" (row 1) off-chevron: selects it.
	m, cmd = m.ClickRow(1, 6)
	require.NotNil(t, cmd)
	sel, ok = cmd().(tree.CommandSelectedMsg)
	require.True(t, ok, "first click off-chevron on runnable parent must emit CommandSelectedMsg")
	assert.Equal(t, "parent", sel.Node.Name)

	// Click "parent" on chevron (depth=1 -> chevron cols 2..3): expands children.
	m, cmd = m.ClickRow(1, 2)
	require.NotNil(t, cmd)
	assert.IsType(t, tree.CommandHighlightedMsg{}, cmd())
	assert.Contains(t, m.View(), "child", "clicking chevron on runnable parent must expand children")

	// Re-clicking already-focused runnable parent off-chevron toggles collapse (wasCursor branch).
	m, cmd = m.ClickRow(1, 6)
	require.NotNil(t, cmd)
	assert.IsType(t, tree.CommandHighlightedMsg{}, cmd())
	assert.NotContains(t, m.View(), "child", "re-clicking already-focused runnable parent off-chevron must collapse it")

	// BlurSearch exits search input mode while preserving active query.
	m, _ = m.Update(keyMsg("/"))
	m = typeTreeSearch(m, "stat")
	require.True(t, m.IsSearching())
	m = m.BlurSearch()
	assert.False(t, m.IsSearching())
	assert.Equal(t, "stat", m.Query())
}
