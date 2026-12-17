package model

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/spf13/cobra"

	"github.com/oakwood-commons/cobra-explorer/internal/builder"
	"github.com/oakwood-commons/cobra-explorer/internal/clipboard"
	"github.com/oakwood-commons/cobra-explorer/internal/flaginput"
	"github.com/oakwood-commons/cobra-explorer/internal/layout"
	"github.com/oakwood-commons/cobra-explorer/internal/scrollbar"
	"github.com/oakwood-commons/cobra-explorer/internal/search"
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

// flagSuggestionsMsg delivers asynchronously computed Cobra completion
// suggestions for a flag currently being edited.
type flagSuggestionsMsg struct {
	nodeKey     string
	flagName    string
	suggestions []string
}

// copyResultMsg delivers the outcome of an asynchronous native clipboard write.
type copyResultMsg struct {
	cmdStr string
	err    error
}

// commandDraft preserves a command's entered flags and positional arguments
// across tree navigation within the same TUI session.
type commandDraft struct {
	built      *builder.BuiltCommand
	argSpecs   []tree.ArgInfo
	argInputs  []flaginput.FlagInput
	argValues  []string
	argsErr    error
	flagInputs []flaginput.FlagInput
}

// Clipboard copy feedback states.
type copyState int

const (
	copyNone copyState = iota
	copyOK
	copyOSC52
	copyFailed
)

// Model is the top-level Bubble Tea model.
type Model struct {
	treeRoot *tree.CommandNode
	treeM    tree.Model
	descVP   viewport.Model
	clip     clipboard.Clipboard
	ly       layout.Layout
	theme    theme.Theme
	themeSet bool // true once a theme is explicitly configured, auto-detected, or cycled

	// Help modal overlay (? key).
	showHelp bool
	helpVP   viewport.Model

	// Theme picker modal overlay (t key).
	pickingTheme bool
	themeNames   []string
	themeCursor  int
	themeScroll  int
	preTheme     theme.Theme
	preThemeSet  bool

	// Click-and-drag text selection state.
	sel           textSelection
	selCopyNotice string
	selCopyErr    bool

	// Current command state.
	built         *builder.BuiltCommand
	argSpecs      []tree.ArgInfo
	argInputs     []flaginput.FlagInput
	argValues     []string
	argsErr       error // cached BuiltCommand.ArgsError() so View() does not re-invoke cmd.Args per frame
	flagInputs    []flaginput.FlagInput
	flagCursor    int
	flagScroll    int
	cmdScroll     int
	editing       bool
	editErr       string
	descContent   string
	descLineCount int    // wrapped line count of command descContent (independent of flag detail viewport)
	descSubject   string // tracks displayed viewport subject to reset scroll only on subject switch

	// Input panel search / filter state (visibleInputs maps row -> raw input index).
	flagSearching      bool
	flagSearchInput    textinput.Model
	flagQuery          string
	preFlagSearchQuery string
	preFlagSearchRaw   int
	hideInherited      bool // persists across command switches in the session
	requiredOnly       bool // resets on command switch
	visibleInputs      []int

	// Session caches.
	drafts            map[string]commandDraft
	suggestionCache   map[string][]string
	suggestionPending map[string]bool

	// Focus.
	zone  int
	zones []int

	// Status.
	binaryName  string
	showHidden  bool
	copyStatus  copyState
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
	Clipboard  clipboard.Clipboard // optional; defaults to clipboard.New()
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

	clip := opts.Clipboard
	if clip == nil {
		clip = clipboard.New()
	}

	m := Model{
		treeRoot:          treeRoot,
		treeM:             tree.NewModel(treeRoot, th).SetFocused(true),
		descVP:            viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
		helpVP:            viewport.New(viewport.WithWidth(60), viewport.WithHeight(20)),
		flagSearchInput:   search.NewInput("search flags...", th),
		preFlagSearchRaw:  -1,
		clip:              clip,
		theme:             th,
		themeSet:          opts.ThemeSet,
		binaryName:        binaryName,
		showHidden:        opts.ShowHidden,
		zone:              ZoneTree,
		zones:             []int{ZoneTree, ZoneCommand},
		drafts:            make(map[string]commandDraft),
		suggestionCache:   make(map[string][]string),
		suggestionPending: make(map[string]bool),
	}
	m.descVP.Style = m.theme.Body
	m.selectNode(treeRoot)
	return m
}

func (m Model) Init() tea.Cmd {
	if !m.themeSet {
		return tea.RequestBackgroundColor
	}
	return nil
}

// Update handles messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.sel.clear()
		m.selCopyNotice = ""
		m.selCopyErr = false
		m.reflow()
		m.ready = true
		return m, nil

	case tea.BackgroundColorMsg:
		if !m.themeSet && !m.pickingTheme {
			if !msg.IsDark() {
				m.applyTheme(theme.Light())
			}
			m.themeSet = true
		}
		return m, nil

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		m.selCopyNotice = ""
		m.selCopyErr = false
		if m.sel.active && msg.String() == "esc" {
			m.sel.clear()
			return m, nil
		}
		if m.sel.active || m.sel.pressing {
			m.sel.clear()
		}
		if m.showHelp {
			return m.handleHelp(msg)
		}
		if m.pickingTheme {
			return m.handleThemePicker(msg)
		}
		// While a flag is being edited or a search prompt is open, every other
		// key belongs to the active input so global shortcuts like "q" or Tab
		// are typed instead of triggering.
		if m.editing {
			return m.handleFlagEdit(msg)
		}
		if m.treeM.IsSearching() {
			return m.handleTree(msg)
		}
		if m.flagSearching {
			return m.handleFlagSearch(msg)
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
		case "t":
			m.openThemePicker()
			return m, nil
		case "?":
			m.openHelp()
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

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case tea.MouseMotionMsg:
		return m.handleMouseMotion(msg)

	case tea.MouseReleaseMsg:
		return m.handleMouseRelease(msg)

	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)

	case selectionCopyResultMsg:
		return m.handleSelectionCopyResult(msg)

	case tea.PasteMsg:
		switch {
		case m.editing:
			if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
				fi, _ := m.inputAt(rawIdx)
				if ph, ok := fi.(flaginput.PasteHandler); ok {
					fi = ph.HandlePaste(msg)
					m.setInputAt(rawIdx, fi)
					m.refreshEditErr(fi)
				}
			}
		case m.treeM.IsSearching():
			var cmd tea.Cmd
			m.treeM, cmd = m.treeM.Update(msg)
			return m, cmd
		case m.flagSearching:
			m.flagSearchInput, _ = m.flagSearchInput.Update(msg)
			m.flagQuery = strings.TrimSpace(m.flagSearchInput.Value())
			m.recomputeVisibleInputs()
			m.syncDescViewport()
		}
		return m, nil

	case flagSuggestionsMsg:
		cacheKey := suggestionCacheKey(msg.nodeKey, msg.flagName)
		delete(m.suggestionPending, cacheKey)
		m.suggestionCache[cacheKey] = msg.suggestions
		if m.editing && m.built != nil && m.built.Node.CommandString() == msg.nodeKey {
			if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
				fi, argIdx := m.inputAt(rawIdx)
				if argIdx < 0 && fi.Flag().Name == msg.flagName {
					if sug, ok := fi.(flaginput.Suggester); ok {
						sug.SetSuggestions(msg.suggestions)
					}
				}
			}
		}
		return m, nil

	case copyResultMsg:
		// Drop stale results if the user switched commands or edited flags
		// while the clipboard command was running.
		if m.built == nil || m.built.String() != msg.cmdStr {
			return m, nil
		}
		switch {
		case msg.err == nil:
			m.copyStatus = copyOK
		case errors.Is(msg.err, clipboard.ErrUnavailable):
			m.copyStatus = copyOSC52
		default:
			m.copyStatus = copyFailed
		}
		m.clampCmdScroll()
		// Always emit OSC 52 as well: complements native copy inside tmux/SSH
		// and serves as a fallback when a native clipboard helper fails (e.g.
		// stale DISPLAY over SSH).
		return m, tea.SetClipboard(msg.cmdStr)

	case tree.CommandHighlightedMsg:
		m.selectNode(msg.Node)
		return m, nil

	case tree.CommandSelectedMsg:
		m.selectNode(msg.Node)
		if m.totalInputs() > 0 {
			m.setZone(ZoneFlags)
		} else {
			m.setZone(ZoneCommand)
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
	if m.totalInputs() == 0 {
		return m, nil
	}
	switch msg.String() {
	case "/":
		m.preFlagSearchQuery = m.flagQuery
		if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
			m.preFlagSearchRaw = rawIdx
		} else {
			m.preFlagSearchRaw = -1
		}
		m.flagSearching = true
		m.flagSearchInput.SetValue(m.flagQuery)
		m.flagSearchInput.CursorEnd()
		_ = m.flagSearchInput.Focus()
		m.scrollFlags()
		return m, nil
	case "i":
		m.hideInherited = !m.hideInherited
		m.recomputeVisibleInputs()
		m.syncDescViewport()
		return m, nil
	case "r":
		m.requiredOnly = !m.requiredOnly
		m.recomputeVisibleInputs()
		m.syncDescViewport()
		return m, nil
	case "esc":
		switch {
		case m.flagQuery != "":
			m.flagQuery = ""
			m.flagSearchInput.SetValue("")
		case m.requiredOnly || m.hideInherited:
			m.requiredOnly = false
			m.hideInherited = false
		default:
			return m, nil
		}
		m.recomputeVisibleInputs()
		m.syncDescViewport()
		return m, nil
	case "pgdown", "ctrl+d":
		m.descVP.HalfPageDown()
		return m, nil
	case "pgup", "ctrl+u":
		m.descVP.HalfPageUp()
		return m, nil
	}

	visTotal := len(m.visibleInputs)
	if visTotal == 0 {
		return m, nil
	}
	switch msg.String() {
	case "j", "down":
		if m.flagCursor < visTotal-1 {
			m.flagCursor++
			m.scrollFlags()
			m.syncDescViewport()
		}
	case "k", "up":
		if m.flagCursor > 0 {
			m.flagCursor--
			m.scrollFlags()
			m.syncDescViewport()
		}
	case "enter":
		rawIdx, ok := m.rawInputIndex(m.flagCursor)
		if !ok {
			return m, nil
		}
		fi, argIdx := m.inputAt(rawIdx)
		if argIdx < 0 && fi.Flag().Type == "bool" {
			m.toggleBool(rawIdx - len(m.argInputs))
			return m, nil
		}
		m.editing = true
		fi = fi.Focus()
		m.setInputAt(rawIdx, fi)
		return m, m.maybeLoadSuggestions(fi, argIdx)
	case "space":
		rawIdx, ok := m.rawInputIndex(m.flagCursor)
		if !ok {
			return m, nil
		}
		fi, argIdx := m.inputAt(rawIdx)
		if argIdx < 0 && fi.Flag().Type == "bool" {
			m.toggleBool(rawIdx - len(m.argInputs))
		}
	case "+", "-":
		rawIdx, ok := m.rawInputIndex(m.flagCursor)
		if !ok {
			return m, nil
		}
		fi, argIdx := m.inputAt(rawIdx)
		if argIdx < 0 && fi.Flag().Type == "count" {
			fi = fi.HandleKey(msg)
			m.setInputAt(rawIdx, fi)
			if fi.Value() == "" {
				m.built.UnsetFlag(fi.Flag().Name)
			} else {
				m.built.SetFlag(fi.Flag().Name, fi.Value())
			}
			m.copyStatus = copyNone
			m.clampCmdScroll()
		}
	}
	return m, nil
}

func (m Model) handleFlagSearch(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.flagSearching = false
		m.flagSearchInput.Blur()
		m.scrollFlags()
		return m, nil
	case "esc":
		m.flagSearching = false
		m.flagSearchInput.Blur()
		m.flagQuery = m.preFlagSearchQuery
		m.flagSearchInput.SetValue(m.flagQuery)
		m.recomputeVisibleInputs()
		if m.preFlagSearchRaw >= 0 {
			for visIdx, rawIdx := range m.visibleInputs {
				if rawIdx == m.preFlagSearchRaw {
					m.flagCursor = visIdx
					m.scrollFlags()
					break
				}
			}
		}
		m.preFlagSearchQuery = ""
		m.preFlagSearchRaw = -1
		m.syncDescViewport()
		return m, nil
	case "up", "ctrl+p":
		if m.flagCursor > 0 {
			m.flagCursor--
			m.scrollFlags()
			m.syncDescViewport()
		}
		return m, nil
	case "down", "ctrl+n":
		if m.flagCursor < len(m.visibleInputs)-1 {
			m.flagCursor++
			m.scrollFlags()
			m.syncDescViewport()
		}
		return m, nil
	default:
		m.flagSearchInput, _ = m.flagSearchInput.Update(msg)
		m.flagQuery = strings.TrimSpace(m.flagSearchInput.Value())
		m.recomputeVisibleInputs()
		m.syncDescViewport()
		return m, nil
	}
}

func suggestionCacheKey(nodeKey, flagName string) string {
	return nodeKey + "\x00" + flagName
}

func (m *Model) maybeLoadSuggestions(fi flaginput.FlagInput, argIdx int) tea.Cmd {
	if argIdx >= 0 || m.built == nil {
		return nil
	}
	f := fi.Flag()
	if f.CompletionFunc == nil {
		return nil
	}
	sug, ok := fi.(flaginput.Suggester)
	if !ok {
		return nil
	}
	nodeKey := m.built.Node.CommandString()
	cacheKey := suggestionCacheKey(nodeKey, f.Name)
	if cached, found := m.suggestionCache[cacheKey]; found {
		sug.SetSuggestions(cached)
		return nil
	}
	// Avoid launching duplicate concurrent calls if the user leaves and
	// re-enters edit mode while a previous callback is still in flight.
	if m.suggestionPending[cacheKey] {
		return nil
	}
	m.suggestionPending[cacheKey] = true
	fn := f.CompletionFunc
	flagName := f.Name
	return func() tea.Msg {
		return flagSuggestionsMsg{
			nodeKey:     nodeKey,
			flagName:    flagName,
			suggestions: fn(""),
		}
	}
}

func (m Model) handleFlagEdit(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rawIdx, ok := m.rawInputIndex(m.flagCursor)
	if !ok {
		m.editing = false
		return m, nil
	}
	fi, argIdx := m.inputAt(rawIdx)
	switch msg.String() {
	case "enter", "tab":
		if err := fi.Validate(); err != nil {
			m.editErr = err.Error()
			m.syncDescViewport()
			return m, nil
		}
		fi = fi.Blur()
		m.setInputAt(rawIdx, fi)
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
		m.copyStatus = copyNone
		m.clampCmdScroll()
		m.syncDescViewport()
	case "esc":
		m.cancelFlagEdit()
	default:
		fi = fi.HandleKey(msg)
		m.setInputAt(rawIdx, fi)
		m.refreshEditErr(fi)
	}
	return m, nil
}

func (m *Model) cancelFlagEdit() {
	if !m.editing {
		return
	}
	if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
		fi, argIdx := m.inputAt(rawIdx)
		oldVal := ""
		if argIdx >= 0 {
			oldVal = m.argValues[argIdx]
		} else if m.built != nil {
			oldVal = m.built.FlagValues[fi.Flag().Name]
		}
		m.setInputAt(rawIdx, fi.Blur().SetValue(oldVal))
	}
	m.editing = false
	m.editErr = ""
	m.syncDescViewport()
}

func (m *Model) refreshEditErr(fi flaginput.FlagInput) {
	// Once a validation error is showing, keep it synced to the live buffer
	// so non-editing keys (arrows) don't hide it and fixing the input clears
	// it immediately.
	if m.editErr == "" {
		return
	}
	if err := fi.Validate(); err != nil {
		m.editErr = err.Error()
	} else {
		m.editErr = ""
	}
	m.syncDescViewport()
}

func (m Model) handleCmd(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		if m.built != nil && m.built.IsValid() {
			return m, func() tea.Msg { return ExitCommandMsg{Command: m.built.String()} }
		}
	case "c":
		return m.triggerCopy()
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

func (m Model) triggerCopy() (tea.Model, tea.Cmd) {
	if m.built == nil {
		return m, nil
	}
	cmdStr := m.built.String()
	if !m.clip.Available() {
		// No native clipboard tool (e.g. headless SSH or container):
		// fall back immediately to terminal OSC 52 via Bubble Tea.
		m.copyStatus = copyOSC52
		m.clampCmdScroll()
		return m, tea.SetClipboard(cmdStr)
	}
	clip := m.clip
	return m, func() tea.Msg {
		return copyResultMsg{
			cmdStr: cmdStr,
			err:    clip.Write(cmdStr),
		}
	}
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
	maxScroll := lipgloss.Width(plain) - (m.cmdBarAvail() - m.cmdRightPillWidth())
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

// selectNode updates all state for a newly highlighted/selected node,
// saving and restoring per-command drafts across tree navigation.
func (m *Model) selectNode(node *tree.CommandNode) {
	// Save the outgoing command's draft only when the user actually entered
	// flag or argument values; remove any stale draft if cleared back to empty.
	if m.built != nil {
		outKey := m.built.Node.CommandString()
		if len(m.built.FlagValues) > 0 || len(m.built.Args) > 0 {
			m.drafts[outKey] = commandDraft{
				built:      m.built,
				argSpecs:   m.argSpecs,
				argInputs:  m.argInputs,
				argValues:  append([]string(nil), m.argValues...),
				argsErr:    m.argsErr,
				flagInputs: m.flagInputs,
			}
		} else {
			delete(m.drafts, outKey)
		}
	}

	m.descContent = m.buildDescription(node)
	if node.Runnable {
		key := node.CommandString()
		if draft, ok := m.drafts[key]; ok && draft.built.Node == node {
			m.built = draft.built
			m.argSpecs = draft.argSpecs
			m.argInputs = draft.argInputs
			m.argValues = append([]string(nil), draft.argValues...)
			m.argsErr = draft.argsErr
			m.flagInputs = draft.flagInputs
		} else {
			m.built = builder.NewBuiltCommand(node)
			m.argSpecs = buildArgSpecs(node)
			m.argInputs = createArgInputs(m.argSpecs)
			m.argValues = make([]string, len(m.argSpecs))
			m.argsErr = m.built.ArgsError()
			m.flagInputs = createFlagInputs(node)
		}
		labelW := flaginput.ComputeLabelWidth(m.argInputs, m.flagInputs)
		flaginput.ApplyStyle(m.theme, labelW, m.argInputs, m.flagInputs)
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
	m.copyStatus = copyNone
	// Reset per-command flag filters (search query & required-only) while
	// keeping hideInherited sticky across command switches in the session.
	m.flagSearching = false
	m.flagSearchInput.Blur()
	m.flagSearchInput.SetValue("")
	m.flagQuery = ""
	m.preFlagSearchQuery = ""
	m.preFlagSearchRaw = -1
	m.requiredOnly = false
	m.visibleInputs = nil
	m.recomputeVisibleInputs()

	if m.width > 0 {
		m.reflow()
	}
	m.recomputeZones()
	if !m.zoneActive(m.zone) {
		m.setZone(ZoneTree)
	} else {
		m.syncDescViewport()
	}
}

// reflow recalculates layout and syncs all child sizes.
// This is the ONLY place layout and child dimensions are set.
func (m *Model) reflow() {
	// 1. Compute layout width first using CalculateFit so narrow terminals
	// (between HardMinTermW and MinTermW) never soft-wrap panel borders.
	initial := layout.CalculateFit(m.width, m.height, layout.ContentHints{
		FlagContentRows: m.totalInputs(),
	})
	// Viewport gets the full inner width minus 1 col for scrollbar.
	vpW := initial.DescInnerW - 1
	if vpW < 1 {
		vpW = 1
	}

	// 2. Set viewport width + content so line wrapping is accurate. The
	// viewport cuts overlong lines off instead of wrapping them (and counts
	// unwrapped lines), so wrap on word boundaries before handing it the text.
	m.descVP.SetWidth(vpW)
	m.descVP.SetContent(lipgloss.Wrap(m.descContent, vpW, ""))
	m.descLineCount = m.descVP.TotalLineCount()

	// 3. Compute final layout with actual wrapped line count.
	hints := layout.ContentHints{
		DescContentRows: m.descLineCount,
		FlagContentRows: m.totalInputs(),
	}
	m.ly = layout.CalculateFit(m.width, m.height, hints)

	// 4. Sync child component sizes from layout.
	// Tree content area = innerH - 1 title row. Reserve 1 col for scrollbar.
	treeContentW := m.ly.TreeInnerW - 1
	if treeContentW < 1 {
		treeContentW = 1
	}
	m.treeM = m.treeM.SetSize(treeContentW, layout.ContentRows(m.ly.TreeInnerH))
	// Viewport height = desc content rows (innerH - 1 title row).
	m.descVP.SetHeight(layout.ContentRows(m.ly.DescInnerH))
	m.descSubject = ""
	m.syncDescViewport()
	if m.showHelp {
		m.syncHelpViewport()
	}
	if m.pickingTheme {
		m.clampThemePickerScroll()
	}
}

// applyTheme switches the active theme across every panel, search bar, input
// widget, and viewport in place.
func (m *Model) applyTheme(th theme.Theme) {
	m.theme = th
	m.treeM = m.treeM.SetTheme(th)
	m.descVP.Style = th.Body
	search.ApplyTheme(&m.flagSearchInput, th)
	if len(m.argInputs) > 0 || len(m.flagInputs) > 0 {
		labelW := flaginput.ComputeLabelWidth(m.argInputs, m.flagInputs)
		flaginput.ApplyStyle(th, labelW, m.argInputs, m.flagInputs)
	}
	m.descSubject = ""
	m.syncDescViewport()
	if m.showHelp {
		m.syncHelpViewport()
	}
}

// --- Zone management ---

func (m *Model) setZone(z int) {
	m.zone = z
	m.treeM = m.treeM.SetFocused(m.zone == ZoneTree)
	m.clampCmdScroll()
	m.syncDescViewport()
}

func (m *Model) recomputeZones() {
	m.zones = []int{ZoneTree}
	if m.descLineCount > m.descVP.Height() {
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
	m.setZone(m.zones[idx])
}

// syncDescViewport loads either the active command description or the focused
// flag/argument details into descVP so both share word wrapping and scrolling.
func (m *Model) syncDescViewport() {
	vpW := m.ly.DescInnerW - 1
	if vpW < 1 {
		vpW = m.descVP.Width()
	}
	if vpW < 1 {
		vpW = 80
	}

	content := m.descContent
	subject := "cmd:"
	if c := m.treeM.Cursor(); c != nil {
		subject += c.CommandString()
	}
	if flagContent := m.descBodyContent(); flagContent != "" {
		content = flagContent
		if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
			fi, argIdx := m.inputAt(rawIdx)
			if argIdx >= 0 {
				subject = fmt.Sprintf("arg:%s:%d", subject, argIdx)
			} else {
				subject = fmt.Sprintf("flag:%s:%s", subject, fi.Flag().Name)
			}
		}
	}

	m.descVP.SetWidth(vpW)
	m.descVP.SetContent(lipgloss.Wrap(content, vpW, ""))
	if subject != m.descSubject {
		m.descVP.GotoTop()
		m.descSubject = subject
	}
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
	m.copyStatus = copyNone
	m.clampCmdScroll()
}

func (m *Model) scrollFlags() {
	vis := m.flagListRows()
	if vis <= 0 {
		m.flagScroll = 0
		return
	}
	if m.flagCursor < m.flagScroll {
		m.flagScroll = m.flagCursor
	}
	if m.flagCursor >= m.flagScroll+vis {
		m.flagScroll = m.flagCursor - vis + 1
	}
	if m.flagScroll < 0 {
		m.flagScroll = 0
	}
}

func (m Model) flagListRows() int {
	vis := layout.ContentRows(m.ly.FlagsInnerH)
	if m.flagSearching {
		if vis <= 1 {
			return 0
		}
		return vis - 1
	}
	if vis < 1 {
		return 1
	}
	return vis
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
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) View() tea.View {
	if !m.ready {
		return newAltView("Initializing...")
	}
	if m.width < layout.HardMinTermW || m.height < layout.HardMinTermH {
		msg := fmt.Sprintf("Terminal too small (min %dx%d)", layout.HardMinTermW, layout.HardMinTermH)
		if m.width > 0 {
			msg = ansi.Truncate(msg, m.width, "")
		}
		placed := lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			m.theme.Warning.Render(msg),
			lipgloss.WithWhitespaceStyle(m.theme.Whitespace))
		return newAltView(placed)
	}

	screen := m.renderScreen()
	if m.sel.active {
		screen = applySelectionHighlight(screen, m.sel, m.theme.TreeCursor)
	}
	return newAltView(screen)
}

func (m Model) renderScreen() string {
	header := m.headerBar()

	treePanel := m.borderedPanel(m.zone == ZoneTree, m.ly.TreeInnerW, m.ly.TreeInnerH,
		m.theme.Subheading.Render(m.treePanelTitle())+"\n"+m.treeBody())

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
	screen := m.theme.Base.Width(m.width).Height(m.height).Render(view)
	switch {
	case m.showHelp:
		screen = m.renderHelpOverlay(screen)
	case m.pickingTheme:
		screen = m.renderThemeOverlay(screen)
	}
	return screen
}

func (m Model) footerBar() string {
	var text string
	style := m.theme.Dim
	switch {
	case m.zone == ZoneFlags && m.editing && m.editErr != "":
		text = "  " + m.editErr + "  (fix or Esc: cancel)"
		style = m.theme.Error
	case m.selCopyNotice != "":
		text = "  " + m.selCopyNotice + "  (Esc or click to clear)"
		if m.selCopyErr {
			style = m.theme.Error
		} else {
			style = m.theme.Success
		}
	default:
		text = "  " + m.footerHints()
	}
	if m.width > 0 {
		text = ansi.Truncate(text, m.width, "")
	}
	return style.Width(m.width).Render(text)
}

type headerLayout struct {
	pill       string
	themeLabel string
	helpLabel  string
	themeX     int
	helpX      int
}

// computeHeaderLayout computes the left title pill and right-aligned header
// badges once so headerBar rendering and mouse hit-testing stay in exact sync.
func (m Model) computeHeaderLayout() headerLayout {
	pill := m.theme.Title.Render(" " + m.binaryName + " explore ")
	hl := headerLayout{pill: pill}
	if m.width <= 0 {
		return hl
	}
	if lipgloss.Width(pill) >= m.width {
		hl.pill = ansi.Truncate(pill, m.width, "")
		return hl
	}

	pillW := lipgloss.Width(pill)
	const helpLabel = "?: help "
	helpW := lipgloss.Width(helpLabel)
	if m.theme.Name != "" {
		themeLabel := "theme: " + m.theme.Name
		fullW := lipgloss.Width(themeLabel) + 2 + helpW
		if pillW+2+fullW <= m.width {
			hl.themeLabel = themeLabel
			hl.helpLabel = helpLabel
			hl.themeX = m.width - fullW
			hl.helpX = m.width - helpW
			return hl
		}
	}
	if pillW+2+helpW <= m.width {
		hl.helpLabel = helpLabel
		hl.helpX = m.width - helpW
	}
	return hl
}

// headerBar renders the title pill on the left and a subtle theme/help status
// indicator on the right, filled to the full terminal width with the theme's
// surface background.
func (m Model) headerBar() string {
	hl := m.computeHeaderLayout()
	if m.width <= 0 || hl.helpLabel == "" {
		if m.width <= 0 {
			return hl.pill
		}
		return lipgloss.PlaceHorizontal(m.width, lipgloss.Left, hl.pill,
			lipgloss.WithWhitespaceStyle(m.theme.Whitespace))
	}

	var meta string
	var metaStartX int
	if hl.themeLabel != "" {
		meta = m.theme.Dim.Render(hl.themeLabel + "  " + hl.helpLabel)
		metaStartX = hl.themeX
	} else {
		meta = m.theme.Dim.Render(hl.helpLabel)
		metaStartX = hl.helpX
	}
	gap := metaStartX - lipgloss.Width(hl.pill)
	if gap < 0 {
		gap = 0
	}
	return hl.pill + m.theme.Whitespace.Render(strings.Repeat(" ", gap)) + meta
}

// borderedPanel sizes content to exact inner dimensions, then wraps in a border.
// lipgloss.Place pads but does NOT truncate, so we clip both width and height.
func (m Model) borderedPanel(focused bool, w, h int, content string) string {
	rawLines := strings.Split(content, "\n")
	if len(rawLines) > h {
		rawLines = rawLines[:h]
	}
	for i, line := range rawLines {
		if w > 0 && lipgloss.Width(line) > w {
			rawLines[i] = ansi.Truncate(line, w, "")
		}
	}
	clipped := strings.Join(rawLines, "\n")

	placed := lipgloss.Place(w, h, lipgloss.Left, lipgloss.Top, clipped,
		lipgloss.WithWhitespaceStyle(m.theme.Whitespace))

	// Guard against any extra lines from Place.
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
	if m.zone == ZoneFlags {
		if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
			fi, argIdx := m.inputAt(rawIdx)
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
	}
	title := "Details"
	if c := m.treeM.Cursor(); c != nil {
		title = c.CommandString()
	}
	return m.theme.Subheading.Render(title)
}

func (m Model) descBodyContent() string {
	// When inputs zone is focused, show argument or flag details instead of command description.
	if m.zone == ZoneFlags {
		if rawIdx, ok := m.rawInputIndex(m.flagCursor); ok {
			fi, argIdx := m.inputAt(rawIdx)
			if argIdx >= 0 {
				return m.buildArgDetail(argIdx, m.argSpecs[argIdx])
			}
			return m.buildFlagDetail(fi.Flag())
		}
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
	if f.Type == "stringArray" {
		sb.WriteString("Multi-value: Alt+Enter or Ctrl+N adds another entry (commas stay literal)\n")
	}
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

func (m Model) treePanelTitle() string {
	if q := m.treeM.Query(); q != "" {
		return "Commands [/" + q + "]"
	}
	return "Commands"
}

func (m Model) treeBody() string {
	listH := m.treeM.ListHeight()
	content := m.treeM.View()
	if m.treeM.TotalCount() > listH && listH > 0 {
		// Pad content to fill panel width minus scrollbar column.
		colW := m.ly.TreeInnerW - 1
		content = m.theme.Body.Width(colW).Render(content)
		bar := scrollbar.Render(listH, m.treeM.TotalCount(), m.treeM.ScrollOffset(),
			m.theme.Scrollbar)
		content = lipgloss.JoinHorizontal(lipgloss.Top, content, bar)
	}
	if m.treeM.IsSearching() {
		return m.treeM.SearchView(m.ly.TreeInnerW) + "\n" + content
	}
	return content
}

func (m Model) descBody() string {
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
	var base string
	switch {
	case hasArgs && hasFlags:
		base = "Arguments & Flags"
	case hasArgs:
		base = "Arguments"
	default:
		base = "Flags"
	}
	var badges []string
	if m.hideInherited {
		badges = append(badges, "[local]")
	}
	if m.requiredOnly {
		badges = append(badges, "[required]")
	}
	if m.flagQuery != "" {
		badges = append(badges, "[/"+m.flagQuery+"]")
	}
	if len(badges) > 0 {
		return base + " " + strings.Join(badges, " ")
	}
	return base
}

func (m Model) flagSearchView(width int) string {
	return search.RenderBar(m.flagSearchInput, width, m.theme)
}

func (m Model) flagsBody() string {
	if m.totalInputs() == 0 {
		if m.built == nil {
			return m.theme.Dim.Render("  Select a runnable command")
		}
		return m.theme.Dim.Render("  No flags")
	}

	searchPrefix := ""
	if m.flagSearching {
		searchPrefix = m.flagSearchView(m.ly.FlagsInnerW) + "\n"
	}

	visTotal := len(m.visibleInputs)
	if visTotal == 0 {
		switch {
		case m.flagSearching:
			return searchPrefix + m.theme.Dim.Render("  No matching inputs (Esc to cancel search)")
		case m.flagQuery != "":
			return searchPrefix + m.theme.Dim.Render("  No matching inputs (Esc to clear search)")
		default:
			return searchPrefix + m.theme.Dim.Render("  No matching inputs (i/r/Esc to clear filters)")
		}
	}

	vis := m.flagListRows()
	if vis <= 0 {
		return strings.TrimSuffix(searchPrefix, "\n")
	}
	end := m.flagScroll + vis
	if end > visTotal {
		end = visTotal
	}

	var sb strings.Builder
	indent := m.theme.Whitespace.Render("  ")
	for i := m.flagScroll; i < end; i++ {
		rawIdx := m.visibleInputs[i]
		fi, _ := m.inputAt(rawIdx)
		cur := i == m.flagCursor && m.zone == ZoneFlags
		edit := m.editing && cur
		sb.WriteString(indent + fi.Render(cur, edit, m.ly.FlagsInnerW-3) + "\n")
	}

	content := sb.String()
	if visTotal > vis {
		// Pad content to fill panel width minus scrollbar column so bar is at far right.
		colW := m.ly.FlagsInnerW - 1
		content = m.theme.Body.Width(colW).Render(content)
		bar := scrollbar.Render(vis, visTotal, m.flagScroll,
			m.theme.Scrollbar)
		content = lipgloss.JoinHorizontal(lipgloss.Top, content, bar)
	}
	return searchPrefix + content
}

func (m Model) cmdBarContent() string {
	if m.built == nil {
		return m.theme.Dim.Render("  No command selected")
	}

	plain, styled := m.builtCmdParts()

	// Reserve space at the right edge for the clickable [Copy] pill or copy
	// status badge so it stays visible regardless of horizontal scroll.
	pillPlain, pillStyled := m.cmdRightPill()
	pillW := lipgloss.Width(pillPlain)

	// Columns available for command text after the "> " prefix, the preview
	// style's horizontal padding, and the right-hand pill.
	avail := m.cmdBarAvail() - pillW
	if avail < 1 {
		avail = 1
	}

	var body string
	if lipgloss.Width(plain) <= avail {
		// Everything fits: render the fully styled version unchanged.
		body = styled
	} else {
		// Overflow: horizontally scroll the plain text so the whole command is
		// reachable via ←/→. Styling is dropped while scrolling since the
		// visible window is a substring.
		body = windowText(plain, m.cmdScroll, avail)
	}
	left := m.theme.CommandPreview.Render("> " + body)
	if pillStyled == "" {
		return left
	}
	gap := m.ly.CmdBarInnerW - lipgloss.Width(left) - pillW
	if gap < 0 {
		gap = 0
	}
	return left + m.theme.Whitespace.Render(strings.Repeat(" ", gap)) + pillStyled
}

func (m Model) cmdRightPill() (plain, styled string) {
	if m.built == nil {
		return "", ""
	}
	if badgePlain, badgeStyled := m.copyBadge(); badgePlain != "" {
		return badgePlain, badgeStyled
	}
	const label = "[Copy]"
	// Ensure the bar has room for "> ", preview padding, a few command chars, and "  [Copy]".
	if m.ly.CmdBarInnerW < lipgloss.Width("  "+label)+8 {
		return "", ""
	}
	style := m.theme.Dim
	if m.zone == ZoneCommand {
		style = m.theme.Subheading
	}
	return "  " + label, m.theme.Whitespace.Render("  ") + style.Render(label)
}

func (m Model) copyBadge() (plain, styled string) {
	if m.zone != ZoneCommand {
		return "", ""
	}
	var label string
	var style lipgloss.Style
	switch m.copyStatus {
	case copyNone:
		return "", ""
	case copyOK:
		label, style = "✓ Copied", m.theme.Success
	case copyOSC52:
		label, style = "Sent (OSC 52)", m.theme.Success
	case copyFailed:
		label, style = "✗ Failed (OSC 52)", m.theme.Error
	default:
		return "", ""
	}
	return "  " + label, m.theme.Whitespace.Render("  ") + style.Render(label)
}

// cmdRightPillWidth returns the number of columns reserved on the right of the
// command bar for the copy action pill or status badge (0 when hidden).
func (m Model) cmdRightPillWidth() int {
	plain, _ := m.cmdRightPill()
	return lipgloss.Width(plain)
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
// display columns (grapheme- and wide-character-safe), adding "<"/">" overflow
// markers when content extends beyond the visible window. scroll is the number
// of display columns hidden on the left.
func windowText(s string, scroll, width int) string {
	totalW := lipgloss.Width(s)
	if totalW <= width {
		return s
	}
	if width < 3 {
		width = 3
	}

	maxScroll := totalW - width
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}

	start := scroll
	end := start + width
	leftMark := start > 0
	rightMark := end < totalW

	// Reserve a column for each marker so the total width stays constant.
	maxSegW := width
	if leftMark {
		start++
		maxSegW--
	}
	if rightMark {
		end--
		maxSegW--
	}
	if start > end {
		start = end
	}

	seg := ansi.Cut(s, start, end)
	// When start or end falls inside a 2-cell wide grapheme (CJK/emoji),
	// ansi.Cut includes the whole glyph. Trim inward so markers + seg never
	// exceed width display columns.
	for lipgloss.Width(seg) > maxSegW && start < end {
		if leftMark && !rightMark {
			start++
		} else {
			end--
		}
		seg = ansi.Cut(s, start, end)
	}

	var b strings.Builder
	if leftMark {
		b.WriteString("<")
	}
	b.WriteString(seg)
	if rightMark {
		b.WriteString(">")
	}
	return b.String()
}

func (m Model) footerHints() string {
	if m.showHelp {
		return "↑/↓: scroll  │  ?/Esc/Enter/q: close help  │  Ctrl+C: quit"
	}
	if m.pickingTheme {
		return "↑/↓: preview  │  Enter: select theme  Esc/t/q: cancel  │  Ctrl+C: quit"
	}
	if m.treeM.IsSearching() || m.flagSearching {
		return "Type to search  │  ↑/↓: navigate  Enter: apply search  Esc: cancel search  │  Ctrl+C: quit"
	}
	if m.zone == ZoneFlags && m.editing {
		return "Enter/Tab: confirm  │  Esc: cancel  │  Ctrl+C: quit"
	}
	common := "Tab: next zone"
	global := "  │  t: theme  q: quit"
	switch m.zone {
	case ZoneTree:
		if m.treeM.HasFilter() {
			return common + "  │  ↑/↓: navigate  /: search  Esc: clear search" + global
		}
		return common + "  │  ↑/↓: navigate  ←/→: collapse/expand  /: search" + global
	case ZoneDesc:
		return common + "  │  ↑/↓: scroll" + global
	case ZoneFlags:
		switch {
		case m.flagQuery != "":
			return common + "  │  ↑/↓: navigate  Enter: edit  /: search  i: local  r: required  Esc: clear search" + global
		case m.hideInherited || m.requiredOnly:
			return common + "  │  ↑/↓: navigate  Enter: edit  /: search  i: local  r: required  Esc: clear filters" + global
		default:
			return common + "  │  ↑/↓: navigate  Enter: edit  /: search  i: local  r: required" + global
		}
	case ZoneCommand:
		return common + "  │  c: copy  Enter: paste  ←/→: scroll" + global
	}
	return common + global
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

func (m Model) rawInputIndex(visIdx int) (int, bool) {
	if visIdx < 0 || visIdx >= len(m.visibleInputs) {
		return -1, false
	}
	return m.visibleInputs[visIdx], true
}

func (m *Model) recomputeVisibleInputs() {
	prevRaw, hadPrev := m.rawInputIndex(m.flagCursor)

	total := m.totalInputs()
	m.visibleInputs = m.visibleInputs[:0]
	for rawIdx := range total {
		fi, argIdx := m.inputAt(rawIdx)
		if !m.inputMatchesFilters(fi, argIdx) {
			continue
		}
		m.visibleInputs = append(m.visibleInputs, rawIdx)
	}

	// Preserve cursor on the same underlying input if it remains visible.
	if hadPrev {
		for visIdx, rawIdx := range m.visibleInputs {
			if rawIdx == prevRaw {
				m.flagCursor = visIdx
				m.scrollFlags()
				return
			}
		}
	}
	m.flagCursor = 0
	m.flagScroll = 0
	m.scrollFlags()
}

func (m Model) inputMatchesFilters(fi flaginput.FlagInput, argIdx int) bool {
	if argIdx >= 0 {
		spec := m.argSpecs[argIdx]
		if m.requiredOnly && !spec.Required {
			return false
		}
		if m.flagQuery != "" {
			ok, _ := search.Match(m.flagQuery, spec.Name, spec.Raw)
			return ok
		}
		return true
	}

	f := fi.Flag()
	if m.hideInherited && f.Inherited {
		return false
	}
	if m.requiredOnly && !f.Required {
		return false
	}
	if m.flagQuery != "" {
		short := ""
		if f.Shorthand != "" {
			short = "-" + f.Shorthand
		}
		if ok, _ := search.Match(m.flagQuery, f.Name, f.Shorthand, short, "--"+f.Name); ok {
			return true
		}
		// Use contiguous substring matching for Usage prose so short queries
		// do not match scattered letters across unrelated descriptions.
		ok, _ := search.MatchSubstring(m.flagQuery, f.Usage)
		return ok
	}
	return true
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
