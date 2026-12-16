package model

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/spf13/cobra"

	"github.com/oakwood-commons/cobra-explorer/internal/builder"
	"github.com/oakwood-commons/cobra-explorer/internal/clipboard"
	"github.com/oakwood-commons/cobra-explorer/internal/flaginput"
	"github.com/oakwood-commons/cobra-explorer/internal/layout"
	"github.com/oakwood-commons/cobra-explorer/internal/scrollbar"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// Focus zones.
const (
	ZoneTree    = 0
	ZoneDesc    = 1
	ZoneFlags   = 2
	ZoneCommand = 3
)

// ExitCommandMsg is sent when the user presses Enter in the command bar.
type ExitCommandMsg struct {
	Command string
}

// Model is the top-level Bubble Tea model.
type Model struct {
	treeRoot *tree.CommandNode
	treeM    tree.Model
	descVP   viewport.Model
	clip     clipboard.Clipboard
	ly       layout.Layout
	theme    theme.Theme

	// Current command state.
	built       *builder.BuiltCommand
	argSpecs    []tree.ArgInfo
	argInputs   []flaginput.FlagInput
	argValues   []string
	argsErr     error // cached BuiltCommand.ArgsError() so View() does not re-invoke cmd.Args per frame
	flagInputs  []flaginput.FlagInput
	flagCursor  int
	flagScroll  int
	cmdScroll   int
	editing     bool
	editErr     string
	descContent string

	// Focus.
	zone  int
	zones []int

	// Status.
	binaryName  string
	showHidden  bool
	copied      bool
	exitCommand string
	width       int
	height      int
	ready       bool
}

// Options configures the model.
type Options struct {
	BinaryName string
	Theme      theme.Theme
	ThemeSet   bool
	ShowHidden bool
	ExcludeCmd *cobra.Command
}

// New creates a new Model.
func New(root *cobra.Command, opts Options) Model {
	buildOpts := tree.BuildOptions{
		ShowHidden:     opts.ShowHidden,
		ShowDeprecated: true,
		BinaryName:     opts.BinaryName,
		ExcludeCmd:     opts.ExcludeCmd,
	}
	if opts.ExcludeCmd == nil {
		buildOpts.ExcludeTopLevelNames = []string{"explore"}
	}
	treeRoot := tree.BuildTree(root, buildOpts)
	th := opts.Theme
	if !opts.ThemeSet {
		th = theme.Default()
	}
	binaryName := opts.BinaryName
	if binaryName == "" {
		binaryName = root.Name()
	}

	m := Model{
		treeRoot:   treeRoot,
		treeM:      tree.NewModel(treeRoot, th),
		descVP:     viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
		clip:       clipboard.New(),
		theme:      th,
		binaryName: binaryName,
		showHidden: opts.ShowHidden,
		zone:       ZoneTree,
		zones:      []int{ZoneTree, ZoneCommand},
	}
	m.descVP.Style = m.theme.Body
	m.selectNode(treeRoot)
	return m
}

func (m Model) Init() tea.Cmd { return nil }

// Update handles messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.reflow()
		m.ready = true
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		// While a flag is being edited, every other key belongs to the field
		// (Enter/Tab commit, Esc cancels), so global shortcuts like "q" are
		// typed instead of triggering.
		if m.editing {
			return m.handleFlagEdit(msg)
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "tab":
			m.cycleZone(1)
			return m, nil
		case "shift+tab":
			m.cycleZone(-1)
			return m, nil
		}
		switch m.zone {
		case ZoneTree:
			return m.handleTree(msg)
		case ZoneDesc:
			return m.handleDesc(msg)
		case ZoneFlags:
			return m.handleFlags(msg)
		case ZoneCommand:
			return m.handleCmd(msg)
		}

	case tree.CommandHighlightedMsg:
		m.selectNode(msg.Node)
		return m, nil

	case tree.CommandSelectedMsg:
		m.selectNode(msg.Node)
		if m.totalInputs() > 0 {
			m.zone = ZoneFlags
		} else {
			m.zone = ZoneCommand
		}
		return m, nil

	case ExitCommandMsg:
		m.exitCommand = msg.Command
		return m, tea.Quit
	}
	return m, nil
}

// --- Key handlers ---

func (m Model) handleTree(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.treeM, cmd = m.treeM.Update(tea.Msg(msg))
	return m, cmd
}

func (m Model) handleDesc(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		m.descVP.ScrollDown(1)
	case "k", "up":
		m.descVP.ScrollUp(1)
	case "d":
		m.descVP.HalfPageDown()
	case "u":
		m.descVP.HalfPageUp()
	}
	return m, nil
}

func (m Model) handleFlags(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	total := m.totalInputs()
	if total == 0 {
		return m, nil
	}
	switch msg.String() {
	case "j", "down":
		if m.flagCursor < total-1 {
			m.flagCursor++
			m.scrollFlags()
		}
	case "k", "up":
		if m.flagCursor > 0 {
			m.flagCursor--
			m.scrollFlags()
		}
	case "enter":
		fi, argIdx := m.inputAt(m.flagCursor)
		if argIdx < 0 && fi.Flag().Type == "bool" {
			m.toggleBool(m.flagCursor - len(m.argInputs))
		} else {
			m.editing = true
			m.setInputAt(m.flagCursor, fi.Focus())
		}
	case "space":
		fi, argIdx := m.inputAt(m.flagCursor)
		if argIdx < 0 && fi.Flag().Type == "bool" {
			m.toggleBool(m.flagCursor - len(m.argInputs))
		}
	}
	return m, nil
}

func (m Model) handleFlagEdit(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	fi, argIdx := m.inputAt(m.flagCursor)
	switch msg.String() {
	case "enter", "tab":
		if err := fi.Validate(); err != nil {
			m.editErr = err.Error()
			return m, nil
		}
		fi = fi.Blur()
		m.setInputAt(m.flagCursor, fi)
		switch {
		case argIdx >= 0:
			m.argValues[argIdx] = fi.Value()
			m.syncArgs()
		case fi.Value() == "":
			m.built.UnsetFlag(fi.Flag().Name)
		default:
			m.built.SetFlag(fi.Flag().Name, fi.Value())
		}
		m.editing = false
		m.editErr = ""
	case "esc":
		oldVal := ""
		if argIdx >= 0 {
			oldVal = m.argValues[argIdx]
		} else if m.built != nil {
			oldVal = m.built.FlagValues[fi.Flag().Name]
		}
		m.setInputAt(m.flagCursor, fi.Blur().SetValue(oldVal))
		m.editing = false
		m.editErr = ""
	default:
		fi = fi.HandleKey(msg)
		m.setInputAt(m.flagCursor, fi)
		// Once a validation error is showing, keep it synced to the live
		// buffer so non-editing keys (arrows) don't hide it and fixing the
		// input clears it immediately.
		if m.editErr != "" {
			if err := fi.Validate(); err != nil {
				m.editErr = err.Error()
			} else {
				m.editErr = ""
			}
		}
	}
	return m, nil
}

func (m Model) handleCmd(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.built != nil && m.built.IsValid() {
			return m, func() tea.Msg { return ExitCommandMsg{Command: m.built.String()} }
		}
	case "c":
		if m.built != nil {
			_ = m.clip.Write(m.built.String())
			m.copied = true
		}
	case "l", "right":
		m.cmdScroll++
		m.clampCmdScroll()
	case "h", "left":
		if m.cmdScroll > 0 {
			m.cmdScroll--
		}
	case "0", "home":
		m.cmdScroll = 0
	case "$", "end":
		m.cmdScroll = m.cmdMaxScroll()
	}
	return m, nil
}

// cmdBarAvail returns the number of columns available for command text inside
// the command bar, after reserving space for the "> " prefix (2 columns) and
// the CommandPreview style's horizontal padding (1 column on each side).
func (m Model) cmdBarAvail() int {
	avail := m.ly.CmdBarInnerW - 2 - 2
	if avail < 1 {
		avail = 1
	}
	return avail
}

// cmdMaxScroll returns the largest valid horizontal scroll offset for the
// command bar given the current command string and panel width.
func (m Model) cmdMaxScroll() int {
	if m.built == nil {
		return 0
	}
	plain, _ := m.builtCmdParts()
	maxScroll := len([]rune(plain)) - (m.cmdBarAvail() - m.copiedBadgeWidth())
	if maxScroll < 0 {
		maxScroll = 0
	}
	return maxScroll
}

// clampCmdScroll keeps cmdScroll within valid bounds.
func (m *Model) clampCmdScroll() {
	maxScroll := m.cmdMaxScroll()
	if m.cmdScroll > maxScroll {
		m.cmdScroll = maxScroll
	}
	if m.cmdScroll < 0 {
		m.cmdScroll = 0
	}
}

// --- State management ---

// selectNode updates all state for a newly highlighted/selected node.
func (m *Model) selectNode(node *tree.CommandNode) {
	m.descContent = m.buildDescription(node)
	if node.Runnable {
		m.built = builder.NewBuiltCommand(node)
		m.argSpecs = buildArgSpecs(node)
		m.argInputs = createArgInputs(m.argSpecs)
		m.argValues = make([]string, len(m.argSpecs))
		m.argsErr = m.built.ArgsError()
		m.flagInputs = createFlagInputs(node)
	} else {
		m.built = nil
		m.argSpecs = nil
		m.argInputs = nil
		m.argValues = nil
		m.argsErr = nil
		m.flagInputs = nil
	}
	m.flagCursor = 0
	m.flagScroll = 0
	m.cmdScroll = 0
	m.editing = false
	m.editErr = ""
	m.copied = false

	if m.width > 0 {
		m.reflow()
	}
	m.recomputeZones()
	if !m.zoneActive(m.zone) {
		m.zone = ZoneTree
	}
}

// reflow recalculates layout and syncs all child sizes.
// This is the ONLY place layout and child dimensions are set.
func (m *Model) reflow() {
	// 1. Compute viewport width (horizontal layout is content-independent).
	treeOuterW := int(float64(m.width) * layout.TreeWidthPct)
	rightOuterW := m.width - treeOuterW
	rightInnerW := rightOuterW - layout.BorderSize
	if rightInnerW < 1 {
		rightInnerW = 1
	}
	// Viewport gets the full inner width minus 1 col for scrollbar.
	vpW := rightInnerW - 1
	if vpW < 1 {
		vpW = 1
	}

	// 2. Set viewport width + content so line wrapping is accurate. The
	// viewport cuts overlong lines off instead of wrapping them (and counts
	// unwrapped lines), so wrap on word boundaries before handing it the text.
	m.descVP.SetWidth(vpW)
	m.descVP.SetContent(lipgloss.Wrap(m.descContent, vpW, ""))

	// 3. Compute layout with actual wrapped line count.
	hints := layout.ContentHints{
		DescContentRows: m.descVP.TotalLineCount(),
		FlagContentRows: m.totalInputs(),
	}
	m.ly = layout.Calculate(m.width, m.height, hints)

	// 4. Sync child component sizes from layout.
	// Tree content area = innerH - 1 title row. Reserve 1 col for scrollbar.
	treeContentW := m.ly.TreeInnerW - 1
	if treeContentW < 1 {
		treeContentW = 1
	}
	m.treeM = m.treeM.SetSize(treeContentW, layout.ContentRows(m.ly.TreeInnerH))
	// Viewport height = desc content rows (innerH - 1 title row).
	m.descVP.SetHeight(layout.ContentRows(m.ly.DescInnerH))
	m.descVP.GotoTop()
}

// --- Zone management ---

func (m *Model) recomputeZones() {
	m.zones = []int{ZoneTree}
	if m.descVP.TotalLineCount() > m.descVP.Height() {
		m.zones = append(m.zones, ZoneDesc)
	}
	if m.totalInputs() > 0 {
		m.zones = append(m.zones, ZoneFlags)
	}
	if m.built != nil {
		m.zones = append(m.zones, ZoneCommand)
	}
}

func (m *Model) cycleZone(dir int) {
	idx := m.zoneIndex()
	idx = (idx + dir + len(m.zones)) % len(m.zones)
	m.zone = m.zones[idx]
}

func (m Model) zoneIndex() int {
	for i, z := range m.zones {
		if z == m.zone {
			return i
		}
	}
	return 0
}

func (m Model) zoneActive(z int) bool {
	for _, a := range m.zones {
		if a == z {
			return true
		}
	}
	return false
}

// --- Helpers ---

func (m *Model) toggleBool(idx int) {
	fi := m.flagInputs[idx]
	if fi.Value() == "true" {
		fi = fi.SetValue("false")
	} else {
		fi = fi.SetValue("true")
	}
	m.flagInputs[idx] = fi

	f := fi.Flag()
	if (f.DefValue == "true" && fi.Value() == "true") ||
		(f.DefValue != "true" && fi.Value() != "true") {
		m.built.UnsetFlag(f.Name)
	} else {
		m.built.SetFlag(f.Name, fi.Value())
	}
}

func (m *Model) scrollFlags() {
	vis := layout.ContentRows(m.ly.FlagsInnerH)
	if vis < 1 {
		vis = 1
	}
	if m.flagCursor < m.flagScroll {
		m.flagScroll = m.flagCursor
	}
	if m.flagCursor >= m.flagScroll+vis {
		m.flagScroll = m.flagCursor - vis + 1
	}
}

func (m Model) buildDescription(node *tree.CommandNode) string {
	var sb strings.Builder
	if node.Short != "" {
		sb.WriteString(node.Short + "\n\n")
	}
	if node.Long != "" {
		sb.WriteString(node.Long + "\n\n")
	}
	if node.Deprecated != "" {
		sb.WriteString("DEPRECATED: " + node.Deprecated + "\n\n")
	}
	if node.Runnable {
		use := node.UseLine
		if use == "" {
			use = node.CommandString() + " [flags]"
		}
		sb.WriteString("Usage: " + use + "\n\n")
	}
	if len(node.Aliases) > 0 {
		sb.WriteString("Aliases: " + strings.Join(node.Aliases, ", ") + "\n\n")
	}
	if node.Example != "" {
		sb.WriteString("Examples:\n" + node.Example + "\n\n")
	}
	if len(node.Children) > 0 {
		sb.WriteString("Subcommands:\n")
		for _, ch := range node.Children {
			sb.WriteString("  " + ch.Name)
			if ch.Short != "" {
				sb.WriteString(" - " + ch.Short)
			}
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

// --- View ---

// newAltView wraps a rendered frame in a tea.View that requests the alternate
// screen buffer (full-window mode). In bubbletea v2, AltScreen is set on the
// View returned from View() rather than via a tea.NewProgram option.
func newAltView(content string) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (m Model) View() tea.View {
	if !m.ready {
		return newAltView("Initializing...")
	}

	header := m.headerBar()

	treePanel := m.borderedPanel(m.zone == ZoneTree, m.ly.TreeInnerW, m.ly.TreeInnerH,
		m.theme.Subheading.Render("Commands")+"\n"+m.treeBody())

	descPanel := m.borderedPanel(m.zone == ZoneDesc, m.ly.DescInnerW, m.ly.DescInnerH,
		m.descTitle()+"\n"+m.descBody())

	flagsPanel := m.borderedPanel(m.zone == ZoneFlags, m.ly.FlagsInnerW, m.ly.FlagsInnerH,
		m.theme.Subheading.Render(m.inputsPanelTitle())+"\n"+m.flagsBody())

	right := lipgloss.JoinVertical(lipgloss.Left, descPanel, flagsPanel)
	body := lipgloss.JoinHorizontal(lipgloss.Top, treePanel, right)

	cmdBar := m.borderedPanel(m.zone == ZoneCommand, m.ly.CmdBarInnerW, m.ly.CmdBarInnerH,
		m.cmdBarContent())

	footer := m.footerBar()

	view := lipgloss.JoinVertical(lipgloss.Left, header, body, cmdBar, footer)
	return newAltView(m.theme.Base.Width(m.width).Height(m.height).Render(view))
}

func (m Model) footerBar() string {
	if m.zone == ZoneFlags && m.editing && m.editErr != "" {
		return m.theme.Error.Width(m.width).MaxHeight(1).Render("  " + m.editErr + "  (fix or Esc: cancel)")
	}
	return m.theme.Dim.Width(m.width).Render("  " + m.footerHints())
}

// headerBar renders the title pill filled to the full terminal width so the
// theme background covers the whole header row.
func (m Model) headerBar() string {
	pill := m.theme.Title.Render(" " + m.binaryName + " explore ")
	return lipgloss.PlaceHorizontal(m.width, lipgloss.Left, pill,
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(m.theme.BackgroundColor())))
}

// borderedPanel sizes content to exact inner dimensions, then wraps in a border.
// lipgloss.Place pads but does NOT truncate, so we truncate to exactly h lines.
func (m Model) borderedPanel(focused bool, w, h int, content string) string {
	placed := lipgloss.Place(w, h, lipgloss.Left, lipgloss.Top, content,
		lipgloss.WithWhitespaceStyle(lipgloss.NewStyle().Background(m.theme.BackgroundColor())))

	// Truncate to exactly h lines (Place doesn't clip overflow).
	lines := strings.Split(placed, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	placed = strings.Join(lines, "\n")

	style := m.theme.PanelBorder
	if focused {
		style = m.theme.PanelBorderFocused
	}
	return style.Render(placed)
}

func (m Model) descTitle() string {
	// Show focused argument or flag name when the inputs zone is focused.
	if m.zone == ZoneFlags && m.totalInputs() > 0 {
		fi, argIdx := m.inputAt(m.flagCursor)
		if argIdx >= 0 {
			return m.theme.Subheading.Render("arg: " + m.argSpecs[argIdx].Name)
		}
		f := fi.Flag()
		title := "--" + f.Name
		if f.Shorthand != "" {
			title = "-" + f.Shorthand + ", " + title
		}
		return m.theme.Subheading.Render(title)
	}
	title := "Details"
	if c := m.treeM.Cursor(); c != nil {
		title = c.CommandString()
	}
	return m.theme.Subheading.Render(title)
}

func (m Model) descBodyContent() string {
	// When inputs zone is focused, show argument or flag details instead of command description.
	if m.zone == ZoneFlags && m.totalInputs() > 0 {
		fi, argIdx := m.inputAt(m.flagCursor)
		if argIdx >= 0 {
			return m.buildArgDetail(argIdx, m.argSpecs[argIdx])
		}
		return m.buildFlagDetail(fi.Flag())
	}
	return ""
}

func (m Model) buildArgDetail(idx int, arg tree.ArgInfo) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Positional argument #%d\n\n", idx+1)
	if arg.Required {
		sb.WriteString("Required: yes\n")
	} else {
		sb.WriteString("Required: optional (unless required by command args validator)\n")
	}
	if arg.Variadic {
		sb.WriteString("Variadic: yes (comma-separated values; individual values cannot contain commas)\n")
	}
	if len(arg.ValidValues) > 0 {
		sb.WriteString("\nValid values:\n")
		for _, v := range arg.ValidValues {
			sb.WriteString("  - " + v + "\n")
		}
	}
	return sb.String()
}

func (m Model) buildFlagDetail(f tree.FlagInfo) string {
	var sb strings.Builder

	if m.editing && m.editErr != "" {
		sb.WriteString(m.theme.Error.Render("Error: "+m.editErr) + "\n\n")
	}
	if f.Usage != "" {
		sb.WriteString(f.Usage + "\n\n")
	}
	sb.WriteString("Type: " + f.Type + "\n")
	if f.DefValue != "" && f.DefValue != "0" && f.DefValue != "false" && f.DefValue != "[]" {
		sb.WriteString("Default: " + f.DefValue + "\n")
	}
	if f.Required {
		sb.WriteString("Required: yes\n")
	}
	if f.Inherited {
		sb.WriteString("Inherited: yes (from parent command)\n")
	}
	if m.built != nil {
		writeFlagGroupPeers(&sb, "Required together with: ", f.Name, m.built.Node.RequiredTogether)
		writeFlagGroupPeers(&sb, "One required with: ", f.Name, m.built.Node.OneRequired)
		writeFlagGroupPeers(&sb, "Mutually exclusive with: ", f.Name, m.built.Node.MutuallyExclusive)
	}
	if f.Deprecated != "" {
		sb.WriteString("\nDEPRECATED: " + f.Deprecated + "\n")
	}
	if len(f.ValidValues) > 0 {
		sb.WriteString("\nValid values:\n")
		for _, v := range f.ValidValues {
			sb.WriteString("  - " + v + "\n")
		}
	}
	return sb.String()
}

func writeFlagGroupPeers(sb *strings.Builder, label, flagName string, groups [][]string) {
	for _, group := range groups {
		var peers []string
		found := false
		for _, member := range group {
			if member == flagName {
				found = true
			} else {
				peers = append(peers, "--"+member)
			}
		}
		if found && len(peers) > 0 {
			sb.WriteString(label + strings.Join(peers, ", ") + "\n")
		}
	}
}

func (m Model) treeBody() string {
	content := m.treeM.View()
	if m.treeM.TotalCount() > m.treeM.Height() {
		// Pad content to fill panel width minus scrollbar column.
		colW := m.ly.TreeInnerW - 1
		content = m.theme.Body.Width(colW).Render(content)
		bar := scrollbar.Render(m.treeM.Height(), m.treeM.TotalCount(), m.treeM.ScrollOffset(),
			m.theme.Scrollbar)
		content = lipgloss.JoinHorizontal(lipgloss.Top, content, bar)
	}
	return content
}

func (m Model) descBody() string {
	// Show flag details directly when flags zone is focused. Wrap to the panel
	// inner width so a long flag usage line can't overflow the panel and blow
	// up the surrounding layout (borderedPanel clips the height afterwards).
	if flagContent := m.descBodyContent(); flagContent != "" {
		return m.theme.Body.Width(m.ly.DescInnerW).Render(flagContent)
	}
	content := m.descVP.View()
	if m.descVP.TotalLineCount() > m.descVP.Height() {
		bar := scrollbar.Render(m.descVP.Height(), m.descVP.TotalLineCount(), m.descVP.YOffset(),
			m.theme.Scrollbar)
		content = lipgloss.JoinHorizontal(lipgloss.Top, content, bar)
	}
	return content
}

func (m Model) inputsPanelTitle() string {
	hasArgs := len(m.argInputs) > 0
	hasFlags := len(m.flagInputs) > 0
	switch {
	case hasArgs && hasFlags:
		return "Arguments & Flags"
	case hasArgs:
		return "Arguments"
	default:
		return "Flags"
	}
}

func (m Model) flagsBody() string {
	total := m.totalInputs()
	if total == 0 {
		if m.built == nil {
			return m.theme.Dim.Render("  Select a runnable command")
		}
		return m.theme.Dim.Render("  No flags")
	}

	vis := layout.ContentRows(m.ly.FlagsInnerH)
	if vis < 1 {
		vis = 1
	}
	end := m.flagScroll + vis
	if end > total {
		end = total
	}

	var sb strings.Builder
	for i := m.flagScroll; i < end; i++ {
		fi, _ := m.inputAt(i)
		cur := i == m.flagCursor && m.zone == ZoneFlags
		edit := m.editing && cur
		sb.WriteString("  " + fi.Render(cur, edit, m.ly.FlagsInnerW-3) + "\n")
	}

	content := sb.String()
	if total > vis {
		// Pad content to fill panel width minus scrollbar column so bar is at far right.
		colW := m.ly.FlagsInnerW - 1
		content = m.theme.Body.Width(colW).Render(content)
		bar := scrollbar.Render(vis, total, m.flagScroll,
			m.theme.Scrollbar)
		content = lipgloss.JoinHorizontal(lipgloss.Top, content, bar)
	}
	return content
}

func (m Model) cmdBarContent() string {
	if m.built == nil {
		return m.theme.Dim.Render("  No command selected")
	}

	plain, styled := m.builtCmdParts()

	// Reserve space at the right edge for the copied confirmation so it stays
	// visible regardless of the horizontal scroll position.
	badge := ""
	if m.zone == ZoneCommand && m.copied {
		badge = "  " + m.theme.Success.Render("✓ Copied")
	}

	// Columns available for command text after the "> " prefix, the preview
	// style's horizontal padding, and the (optional) copied badge.
	avail := m.cmdBarAvail() - m.copiedBadgeWidth()
	if avail < 1 {
		avail = 1
	}

	var body string
	if len([]rune(plain)) <= avail {
		// Everything fits: render the fully styled version unchanged.
		body = styled
	} else {
		// Overflow: horizontally scroll the plain text so the whole command is
		// reachable via ←/→. Styling is dropped while scrolling since the
		// visible window is a substring.
		body = windowText(plain, m.cmdScroll, avail)
	}
	return m.theme.CommandPreview.Render("> " + body + badge)
}

// copiedBadgeWidth returns the number of columns reserved on the right of the
// command bar for the copied confirmation (0 when it is not showing).
func (m Model) copiedBadgeWidth() int {
	if m.zone == ZoneCommand && m.copied {
		return 2 + lipgloss.Width("✓ Copied")
	}
	return 0
}

// builtCmdParts returns the command preview both as plain text (for width
// measurement and scrolling) and with styled annotations (for display).
func (m Model) builtCmdParts() (plain, styled string) {
	cmd := m.built.String()
	plain, styled = cmd, cmd
	if missing := m.built.UnsetRequiredFlags(); len(missing) > 0 {
		s := "[missing: " + strings.Join(missing, ", ") + "]"
		plain += "  " + s
		styled += "  " + m.theme.Warning.Render(s)
	}
	if groupErrs := m.built.FlagGroupErrors(); len(groupErrs) > 0 {
		s := "[" + strings.Join(groupErrs, "; ") + "]"
		plain += "  " + s
		styled += "  " + m.theme.Error.Render(s)
	}
	if m.argsErr != nil {
		s := "[args: " + m.argsErr.Error() + "]"
		plain += "  " + s
		styled += "  " + m.theme.Warning.Render(s)
	}
	return plain, styled
}

// windowText returns a horizontally scrolled slice of s that fits within width
// columns, adding "<"/">" overflow markers when content extends beyond the
// visible window. scroll is the number of columns hidden on the left.
func windowText(s string, scroll, width int) string {
	runes := []rune(s)
	n := len(runes)
	if n <= width {
		return s
	}
	if width < 3 {
		width = 3
	}

	maxScroll := n - width
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}

	start := scroll
	end := start + width
	leftMark := start > 0
	rightMark := end < n

	// Reserve a column for each marker so the total width stays constant.
	if leftMark {
		start++
	}
	if rightMark {
		end--
	}
	if start > end {
		start = end
	}

	var b strings.Builder
	if leftMark {
		b.WriteString("<")
	}
	b.WriteString(string(runes[start:end]))
	if rightMark {
		b.WriteString(">")
	}
	return b.String()
}

func (m Model) footerHints() string {
	if m.zone == ZoneFlags && m.editing {
		return "Enter/Tab: confirm  │  Esc: cancel  │  Ctrl+C: quit"
	}
	common := "Tab: next zone"
	switch m.zone {
	case ZoneTree:
		return common + "  │  ↑/↓: navigate  ←/→: collapse/expand  │  q: quit"
	case ZoneDesc:
		return common + "  │  ↑/↓: scroll  │  q: quit"
	case ZoneFlags:
		return common + "  │  ↑/↓: navigate  Enter: edit  Space: toggle bool  │  q: quit"
	case ZoneCommand:
		return common + "  │  Enter: paste to terminal  c: copy  ←/→: scroll  │  q: quit"
	}
	return common + "  │  q: quit"
}

// ExitCommand returns the command string from exit, or empty.
func (m Model) ExitCommand() string {
	return m.exitCommand
}

func createFlagInputs(node *tree.CommandNode) []flaginput.FlagInput {
	flags := node.AllFlags()
	inputs := make([]flaginput.FlagInput, 0, len(flags))
	for _, f := range flags {
		inputs = append(inputs, flaginput.New(f))
	}
	return inputs
}

func buildArgSpecs(node *tree.CommandNode) []tree.ArgInfo {
	if len(node.Args) > 0 {
		return node.Args
	}
	if node.AcceptsArbitraryArgs {
		return []tree.ArgInfo{{Name: "args", Raw: "[args...]", Variadic: true}}
	}
	// Lazily check if a command with no Use placeholders requires positional
	// args via its Cobra Args validator (e.g. ExactArgs(2) with plain Use).
	// Ignore panicked validators so we don't synthesize a spurious slot.
	if node.ArgsValidator != nil {
		if err := node.ArgsValidator(nil); err != nil && !errors.Is(err, tree.ErrArgsValidatorPanicked) {
			return []tree.ArgInfo{{Name: "args", Raw: "<args...>", Required: true, Variadic: true}}
		}
	}
	return nil
}

func createArgInputs(specs []tree.ArgInfo) []flaginput.FlagInput {
	if len(specs) == 0 {
		return nil
	}
	inputs := make([]flaginput.FlagInput, 0, len(specs))
	for _, a := range specs {
		inputs = append(inputs, flaginput.NewArg(a))
	}
	return inputs
}

func (m Model) totalInputs() int {
	return len(m.argInputs) + len(m.flagInputs)
}

func (m Model) inputAt(idx int) (fi flaginput.FlagInput, argIdx int) {
	if idx < len(m.argInputs) {
		return m.argInputs[idx], idx
	}
	return m.flagInputs[idx-len(m.argInputs)], -1
}

func (m *Model) setInputAt(idx int, fi flaginput.FlagInput) {
	if idx < len(m.argInputs) {
		m.argInputs[idx] = fi
		return
	}
	m.flagInputs[idx-len(m.argInputs)] = fi
}

func (m *Model) syncArgs() {
	if m.built == nil {
		return
	}
	var args []string
	var firstEmptyIdx = -1
	var slotErr error

	for i, spec := range m.argSpecs {
		val := m.argValues[i]
		var slotItems []string
		if val != "" {
			if spec.Variadic {
				for _, item := range strings.Split(val, ",") {
					item = strings.TrimSpace(item)
					if item != "" {
						slotItems = append(slotItems, item)
					}
				}
			} else {
				slotItems = []string{val}
			}
		}
		if len(slotItems) == 0 {
			if firstEmptyIdx < 0 {
				firstEmptyIdx = i
			}
			continue
		}
		if firstEmptyIdx >= 0 && slotErr == nil {
			slotErr = fmt.Errorf("%s must be set before %s", m.argSpecs[firstEmptyIdx].Name, spec.Name)
		}
		args = append(args, slotItems...)
	}
	m.built.Args = args
	m.built.ArgSlotError = slotErr
	m.argsErr = m.built.ArgsError()
}
