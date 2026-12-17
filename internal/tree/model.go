package tree

import (
	"maps"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/search"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
)

// Model is the tree navigator TUI sub-model.
type Model struct {
	root     *CommandNode
	cursor   *CommandNode
	expanded map[string]bool
	scroll   int
	width    int
	height   int
	theme    theme.Theme
	focused  bool

	// Flattened visible nodes (recomputed on expand/collapse or filter change).
	visible []*CommandNode

	// Inline fuzzy search / filter state.
	searching         bool
	searchInput       textinput.Model
	query             string
	matched           map[string]bool // pathKey -> directly matched query
	filterInclude     map[string]bool // pathKey -> matched or ancestor of a match
	preSearchCursor   *CommandNode
	preSearchExpanded map[string]bool
}

// NewModel creates a tree navigator for the given command tree.
func NewModel(root *CommandNode, th theme.Theme) Model {
	m := Model{
		root:        root,
		cursor:      root,
		expanded:    map[string]bool{pathKey(root): true},
		theme:       th,
		searchInput: search.NewInput("search commands...", th),
	}
	m.recomputeVisible()
	return m
}

// SetSize updates the viewport dimensions.
func (m Model) SetSize(w, h int) Model {
	m.width = w
	m.height = h
	m.ensureCursorVisible()
	return m
}

// SetFocused updates whether this component has keyboard focus.
func (m Model) SetFocused(focused bool) Model {
	m.focused = focused
	return m
}

// SetTheme updates the active visual theme for the tree and its inline search input.
func (m Model) SetTheme(th theme.Theme) Model {
	m.theme = th
	search.ApplyTheme(&m.searchInput, th)
	return m
}

// BlurSearch exits inline search input mode while keeping any active query applied.
func (m Model) BlurSearch() Model {
	if m.searching {
		m.searching = false
		m.searchInput.Blur()
		m.ensureCursorVisible()
	}
	return m
}

// ScrollBy shifts the visible viewport by delta rows without changing the cursor.
// Because the cursor is left untouched, a subsequent keyboard navigation step
// will snap the viewport back to the cursor via ensureCursorVisible.
func (m Model) ScrollBy(delta int) Model {
	listH := m.ListHeight()
	if listH <= 0 || len(m.visible) <= listH {
		m.scroll = 0
		return m
	}
	m.scroll += delta
	maxScroll := len(m.visible) - listH
	if m.scroll < 0 {
		m.scroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	return m
}

// ClickRow handles a left-click at viewport rowOffset and inner column relX.
// Clicking a group toggles expand/collapse; clicking a runnable leaf selects it;
// clicking a runnable parent toggles expand on its disclosure chevron (or when
// already focused) and selects it otherwise.
func (m Model) ClickRow(rowOffset, relX int) (Model, tea.Cmd) {
	if m.searching {
		m.searching = false
		m.searchInput.Blur()
	}
	idx := m.scroll + rowOffset
	if idx < 0 || idx >= len(m.visible) {
		return m, nil
	}
	node := m.visible[idx]
	wasCursor := m.cursor == node
	m.cursor = node
	m.ensureCursorVisible()

	hasChildren := len(node.Children) > 0
	chevronStart := node.Depth * 2
	onChevron := hasChildren && relX >= chevronStart && relX <= chevronStart+1

	if hasChildren && (!node.Runnable || onChevron || wasCursor) {
		key := pathKey(node)
		m.expanded[key] = !m.expanded[key]
		m.recomputeVisible()
		m.ensureCursorVisible()
		return m, m.emitHighlight()
	}
	if node.Runnable {
		return m, m.selectCmd()
	}
	return m, m.emitHighlight()
}

// Cursor returns the currently highlighted node (nil when a filter has zero matches).
func (m Model) Cursor() *CommandNode {
	return m.cursor
}

// TotalCount returns the total number of visible nodes.
func (m Model) TotalCount() int {
	return len(m.visible)
}

// ScrollOffset returns the current scroll position.
func (m Model) ScrollOffset() int {
	return m.scroll
}

// Height returns the full viewport height assigned to the tree content area.
func (m Model) Height() int {
	return m.height
}

// ListHeight returns the number of rows available for tree nodes (reserving
// 1 row for the inline search bar while searching).
func (m Model) ListHeight() int {
	if m.searching {
		if m.height <= 1 {
			return 0
		}
		return m.height - 1
	}
	return m.height
}

// IsSearching reports whether the inline search input is actively capturing keys.
func (m Model) IsSearching() bool {
	return m.searching
}

// Query returns the active fuzzy filter string (empty when unfiltered).
func (m Model) Query() string {
	return m.query
}

// HasFilter reports whether a non-empty filter is currently applied to the tree.
func (m Model) HasFilter() bool {
	return m.query != ""
}

// Update handles key and paste events when the tree is focused or searching.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if pasteMsg, ok := msg.(tea.PasteMsg); ok {
		if m.searching {
			m.searchInput, _ = m.searchInput.Update(pasteMsg)
			return m.onSearchChanged()
		}
		return m, nil
	}

	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	if m.searching {
		return m.updateSearch(keyMsg)
	}

	switch keyMsg.String() {
	case "/":
		m.startSearch()
		return m, nil
	case "esc":
		if m.query != "" {
			m.clearFilterKeepCursor()
			return m, m.emitHighlight()
		}
		return m, nil
	case "up", "k":
		m.moveCursor(-1)
		return m, m.emitHighlight()
	case "down", "j":
		m.moveCursor(1)
		return m, m.emitHighlight()
	case "right", "l":
		m.expandOrDescend()
		return m, m.emitHighlight()
	case "left", "h":
		m.collapseOrAscend()
		return m, m.emitHighlight()
	case "enter":
		if m.cursor == nil {
			return m, nil
		}
		if m.cursor.Runnable {
			return m, m.selectCmd()
		}
		m.expandOrDescend()
		return m, m.emitHighlight()
	case "home":
		if len(m.visible) > 0 {
			m.cursor = m.visible[0]
			m.scroll = 0
		}
		return m, m.emitHighlight()
	case "end":
		if len(m.visible) > 0 {
			m.cursor = m.visible[len(m.visible)-1]
			m.ensureCursorVisible()
		}
		return m, m.emitHighlight()
	}
	return m, nil
}

func (m *Model) startSearch() {
	if m.query == "" {
		m.preSearchCursor = m.cursor
		m.preSearchExpanded = maps.Clone(m.expanded)
	}
	m.searching = true
	m.searchInput.SetValue(m.query)
	m.searchInput.CursorEnd()
	_ = m.searchInput.Focus()
	m.ensureCursorVisible()
}

func (m Model) updateSearch(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.cancelSearch()
		return m, m.emitHighlight()
	case "enter":
		m.searching = false
		m.searchInput.Blur()
		m.ensureCursorVisible()
		if m.cursor == nil {
			return m, nil
		}
		if m.cursor.Runnable {
			return m, m.selectCmd()
		}
		return m, m.emitHighlight()
	case "up", "ctrl+p":
		m.moveCursor(-1)
		return m, m.emitHighlight()
	case "down", "ctrl+n":
		m.moveCursor(1)
		return m, m.emitHighlight()
	default:
		m.searchInput, _ = m.searchInput.Update(msg)
		return m.onSearchChanged()
	}
}

func (m Model) onSearchChanged() (Model, tea.Cmd) {
	m.query = strings.TrimSpace(m.searchInput.Value())
	m.applyFilter()
	return m, m.emitHighlight()
}

func (m *Model) cancelSearch() {
	m.searching = false
	m.searchInput.Blur()
	m.searchInput.SetValue("")
	m.query = ""
	m.matched = nil
	m.filterInclude = nil
	if m.preSearchExpanded != nil {
		m.expanded = maps.Clone(m.preSearchExpanded)
	}
	m.preSearchExpanded = nil
	m.recomputeVisible()
	if m.preSearchCursor != nil {
		m.cursor = m.preSearchCursor
	} else if len(m.visible) > 0 {
		m.cursor = m.visible[0]
	}
	m.preSearchCursor = nil
	m.ensureCursorVisible()
}

func (m *Model) clearFilterKeepCursor() {
	keep := m.cursor
	m.query = ""
	m.searchInput.SetValue("")
	m.matched = nil
	m.filterInclude = nil
	if m.preSearchExpanded != nil {
		m.expanded = maps.Clone(m.preSearchExpanded)
	}
	m.preSearchExpanded = nil
	m.preSearchCursor = nil
	if keep != nil {
		for cur := keep.Parent; cur != nil; cur = cur.Parent {
			m.expanded[pathKey(cur)] = true
		}
		m.cursor = keep
	} else {
		m.cursor = m.root
	}
	m.recomputeVisible()
	m.ensureCursorVisible()
}

func (m *Model) applyFilter() {
	if m.query == "" {
		m.matched = nil
		m.filterInclude = nil
		if m.preSearchExpanded != nil {
			m.expanded = maps.Clone(m.preSearchExpanded)
		}
		// Keep the current cursor visible even if it was a deep match whose
		// ancestors were collapsed before searching.
		if m.cursor != nil {
			for cur := m.cursor.Parent; cur != nil; cur = cur.Parent {
				m.expanded[pathKey(cur)] = true
			}
		} else if m.preSearchCursor != nil {
			m.cursor = m.preSearchCursor
		}
		m.recomputeVisible()
		if m.cursor == nil && len(m.visible) > 0 {
			m.cursor = m.visible[0]
		}
		m.ensureCursorVisible()
		return
	}

	matched := make(map[string]bool)
	include := make(map[string]bool)
	expanded := make(map[string]bool)

	var bestNode *CommandNode
	bestScore := -1

	var walk func(n *CommandNode) bool
	walk = func(n *CommandNode) bool {
		key := pathKey(n)
		direct, score := matchNode(m.query, n)
		if direct {
			matched[key] = true
			if bestNode == nil || score > bestScore ||
				(score == bestScore && n.Runnable && !bestNode.Runnable) {
				bestNode = n
				bestScore = score
			}
		}
		childMatched := false
		for _, ch := range n.Children {
			if walk(ch) {
				childMatched = true
			}
		}
		if childMatched {
			expanded[key] = true
		}
		if direct || childMatched {
			include[key] = true
			return true
		}
		return false
	}
	walk(m.root)

	m.matched = matched
	m.filterInclude = include
	m.expanded = expanded
	m.recomputeVisible()

	// Preserve current cursor only if it directly matches the new query;
	// otherwise jump straight to the highest-scoring direct match.
	if m.cursor == nil || !matched[pathKey(m.cursor)] {
		m.cursor = bestNode
	}
	m.scroll = 0
	m.ensureCursorVisible()
}

func matchNode(query string, n *CommandNode) (bool, int) {
	// Fuzzy-match against the node's own name and aliases. Match against the
	// multi-segment subcommand path only when query contains whitespace so a
	// single-token search like "/run" does not directly light up every child.
	idCandidates := make([]string, 0, 2+len(n.Aliases))
	idCandidates = append(idCandidates, n.Name)
	idCandidates = append(idCandidates, n.Aliases...)
	if strings.ContainsRune(query, ' ') && len(n.FullPath) > 1 {
		idCandidates = append(idCandidates, strings.Join(n.FullPath[1:], " "))
	}

	okID, scoreID := search.Match(query, idCandidates...)
	// Use contiguous substring matching on Short prose so 2-3 char queries do
	// not match scattered letters across unrelated descriptions.
	okShort, scoreShort := search.MatchSubstring(query, n.Short)
	if okShort {
		// Keep prose matches slightly below identifier matches of equal tier.
		scoreShort = max(1, scoreShort-100)
	}

	switch {
	case okID && okShort:
		return true, max(scoreID, scoreShort)
	case okID:
		return true, scoreID
	case okShort:
		return true, scoreShort
	default:
		return false, 0
	}
}

// SearchView renders the 1-row inline search prompt for the tree panel.
func (m Model) SearchView(width int) string {
	return search.RenderBar(m.searchInput, width, m.theme)
}

// View renders the tree node rows (sized to ListHeight).
func (m Model) View() string {
	listH := m.ListHeight()
	if listH <= 0 {
		return ""
	}
	if len(m.visible) == 0 {
		msg := m.theme.Dim.Render("  No matching commands")
		if m.width > 0 {
			return m.theme.Whitespace.Width(m.width).MaxWidth(m.width).Render(msg)
		}
		return msg
	}

	var sb strings.Builder

	visibleEnd := m.scroll + listH
	if visibleEnd > len(m.visible) {
		visibleEnd = len(m.visible)
	}

	for i := m.scroll; i < visibleEnd; i++ {
		node := m.visible[i]
		line := m.renderNode(node)
		sb.WriteString(line)
		if i < visibleEnd-1 {
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

func (m Model) renderNode(node *CommandNode) string {
	indent := strings.Repeat("  ", node.Depth)

	var icon string
	if len(node.Children) > 0 {
		if m.expanded[pathKey(node)] {
			icon = "v "
		} else {
			icon = "> "
		}
	} else {
		icon = "  "
	}

	label := node.Name

	style := m.theme.TreeNormal
	switch {
	case node == m.cursor && m.focused:
		style = m.theme.TreeCursor
	case node == m.cursor:
		style = m.theme.TreeCursorUnfocused
	case node.Runnable:
		style = m.theme.TreeRunnable
	}

	if node.Deprecated != "" {
		style = style.Strikethrough(true)
	}
	if (!node.Runnable && node.IsLeaf()) ||
		(m.matched != nil && !m.matched[pathKey(node)] && node != m.cursor) {
		style = style.Faint(true)
	}

	suffix := ""
	if node.Runnable && node != m.cursor {
		suffix = " *"
	}

	rendered := style.Render(indent + icon + label + suffix)
	// Pad the row to full width using the theme background so trailing space
	// matches the panel surface instead of the terminal default.
	return m.theme.Whitespace.
		Width(m.width).
		MaxWidth(m.width).
		Render(rendered)
}

func (m *Model) moveCursor(delta int) {
	if len(m.visible) == 0 {
		m.cursor = nil
		return
	}
	idx := m.cursorIndex()
	newIdx := idx + delta
	if newIdx < 0 {
		newIdx = 0
	}
	if newIdx >= len(m.visible) {
		newIdx = len(m.visible) - 1
	}
	if newIdx >= 0 && newIdx < len(m.visible) {
		m.cursor = m.visible[newIdx]
		m.ensureCursorVisible()
	}
}

func (m *Model) expandOrDescend() {
	if m.cursor == nil || len(m.cursor.Children) == 0 {
		return
	}
	if !m.expanded[pathKey(m.cursor)] {
		m.expanded[pathKey(m.cursor)] = true
		m.recomputeVisible()
	}
	// Descend to first visible child (respecting active filter).
	for _, child := range m.cursor.Children {
		if m.filterInclude == nil || m.filterInclude[pathKey(child)] {
			m.cursor = child
			m.ensureCursorVisible()
			return
		}
	}
}

func (m *Model) collapseOrAscend() {
	if m.cursor == nil {
		return
	}
	if m.expanded[pathKey(m.cursor)] && len(m.cursor.Children) > 0 {
		m.expanded[pathKey(m.cursor)] = false
		m.recomputeVisible()
	} else if m.cursor.Parent != nil {
		m.cursor = m.cursor.Parent
		m.ensureCursorVisible()
	}
}

func (m *Model) recomputeVisible() {
	m.visible = m.visible[:0]
	if m.filterInclude != nil && !m.filterInclude[pathKey(m.root)] {
		return
	}
	m.walkVisible(m.root)
}

func (m *Model) walkVisible(node *CommandNode) {
	m.visible = append(m.visible, node)
	if m.expanded[pathKey(node)] {
		for _, child := range node.Children {
			if m.filterInclude != nil && !m.filterInclude[pathKey(child)] {
				continue
			}
			m.walkVisible(child)
		}
	}
}

func (m *Model) cursorIndex() int {
	for i, n := range m.visible {
		if n == m.cursor {
			return i
		}
	}
	return 0
}

func (m *Model) ensureCursorVisible() {
	listH := m.ListHeight()
	if listH <= 0 {
		return
	}
	idx := m.cursorIndex()
	if idx < m.scroll {
		m.scroll = idx
	}
	if idx >= m.scroll+listH {
		m.scroll = idx - listH + 1
	}
}

func (m Model) emitHighlight() tea.Cmd {
	node := m.cursor
	if node == nil {
		return nil
	}
	return func() tea.Msg {
		return CommandHighlightedMsg{Node: node}
	}
}

func (m Model) selectCmd() tea.Cmd {
	node := m.cursor
	return func() tea.Msg {
		return CommandSelectedMsg{Node: node}
	}
}

// SelectNode navigates the tree so the given node is the cursor, clearing any
// active search filter and expanding ancestors as needed.
func (m Model) SelectNode(node *CommandNode) Model {
	m.searching = false
	m.searchInput.Blur()
	m.searchInput.SetValue("")
	m.query = ""
	m.matched = nil
	m.filterInclude = nil
	m.preSearchCursor = nil
	m.preSearchExpanded = nil

	// Expand all ancestors
	cur := node.Parent
	for cur != nil {
		m.expanded[pathKey(cur)] = true
		cur = cur.Parent
	}
	m.recomputeVisible()
	m.cursor = node
	m.ensureCursorVisible()
	return m
}

func pathKey(node *CommandNode) string {
	return strings.Join(node.FullPath, ".")
}
