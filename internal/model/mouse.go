package model

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/layout"
)

const (
	mouseWheelRows    = 3
	mouseWheelCmdCols = 4
)

type rect struct {
	x, y, w, h int
}

func (r rect) contains(px, py int) bool {
	return r.w > 0 && r.h > 0 && px >= r.x && px < r.x+r.w && py >= r.y && py < r.y+r.h
}

func (m Model) treeRect() rect {
	return rect{
		x: 0,
		y: layout.HeaderH,
		w: m.ly.TreeInnerW + layout.BorderSize,
		h: m.ly.TreeInnerH + layout.BorderSize,
	}
}

func (m Model) descRect() rect {
	return rect{
		x: m.ly.TreeInnerW + layout.BorderSize,
		y: layout.HeaderH,
		w: m.ly.DescInnerW + layout.BorderSize,
		h: m.ly.DescInnerH + layout.BorderSize,
	}
}

func (m Model) flagsRect() rect {
	desc := m.descRect()
	return rect{
		x: desc.x,
		y: desc.y + desc.h,
		w: m.ly.FlagsInnerW + layout.BorderSize,
		h: m.ly.FlagsInnerH + layout.BorderSize,
	}
}

func (m Model) cmdBarRect() rect {
	tr := m.treeRect()
	return rect{
		x: 0,
		y: tr.y + tr.h,
		w: m.ly.CmdBarInnerW + layout.BorderSize,
		h: m.ly.CmdBarInnerH + layout.BorderSize,
	}
}

func (m Model) helpModalRect() rect {
	outerW, outerH := m.helpModalSize()
	x := (m.width - outerW) / 2
	if x < 0 {
		x = 0
	}
	y := (m.height - outerH) / 2
	if y < 0 {
		y = 0
	}
	return rect{x: x, y: y, w: outerW, h: outerH}
}

func (m Model) themeModalRect() rect {
	outerW, outerH := m.themeModalSize()
	x := (m.width - outerW) / 2
	if x < 0 {
		x = 0
	}
	y := (m.height - outerH) / 2
	if y < 0 {
		y = 0
	}
	return rect{x: x, y: y, w: outerW, h: outerH}
}

func (m Model) copyPillRect() rect {
	if m.built == nil {
		return rect{}
	}
	pillPlain, _ := m.cmdRightPill()
	label := strings.TrimSpace(pillPlain)
	if label == "" {
		return rect{}
	}
	labelW := lipgloss.Width(label)
	cmd := m.cmdBarRect()
	x := 1 + m.ly.CmdBarInnerW - labelW
	if x < 1 {
		x = 1
	}
	return rect{x: x, y: cmd.y + 1, w: labelW, h: 1}
}

func (m Model) headerButtonRects() (themeBtn, helpBtn rect) {
	hl := m.computeHeaderLayout()
	if hl.themeLabel != "" {
		themeBtn = rect{x: hl.themeX, y: 0, w: lipgloss.Width(hl.themeLabel), h: 1}
	}
	if hl.helpLabel != "" {
		helpBtn = rect{x: hl.helpX, y: 0, w: lipgloss.Width(hl.helpLabel), h: 1}
	}
	return themeBtn, helpBtn
}

func wheelDir(btn tea.MouseButton) int {
	if btn == tea.MouseWheelUp {
		return -1
	}
	if btn == tea.MouseWheelDown {
		return 1
	}
	return 0
}

func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if !m.ready || m.width < layout.HardMinTermW || m.height < layout.HardMinTermH {
		return m, nil
	}
	m.sel.clear()
	m.selCopyNotice = ""
	m.selCopyErr = false

	dir := wheelDir(msg.Button)

	if m.showHelp {
		if dir < 0 {
			m.helpVP.ScrollUp(mouseWheelRows)
		} else if dir > 0 {
			m.helpVP.ScrollDown(mouseWheelRows)
		}
		return m, nil
	}

	if m.pickingTheme {
		if dir < 0 && m.themeCursor > 0 {
			m.themeCursor--
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		} else if dir > 0 && m.themeCursor < len(m.themeNames)-1 {
			m.themeCursor++
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		}
		return m, nil
	}

	x, y := msg.X, msg.Y
	switch {
	case m.treeRect().contains(x, y):
		if dir != 0 {
			m.treeM = m.treeM.ScrollBy(dir * mouseWheelRows)
		}
	case m.descRect().contains(x, y):
		if dir < 0 {
			m.descVP.ScrollUp(mouseWheelRows)
		} else if dir > 0 {
			m.descVP.ScrollDown(mouseWheelRows)
		}
	case m.flagsRect().contains(x, y):
		if dir != 0 {
			m.scrollFlagsBy(dir * mouseWheelRows)
		}
	case m.cmdBarRect().contains(x, y):
		hdir := dir
		if msg.Button == tea.MouseWheelLeft {
			hdir = -1
		}
		if msg.Button == tea.MouseWheelRight {
			hdir = 1
		}
		if hdir < 0 {
			m.cmdScroll -= mouseWheelCmdCols
			if m.cmdScroll < 0 {
				m.cmdScroll = 0
			}
		} else if hdir > 0 {
			m.cmdScroll += mouseWheelCmdCols
			m.clampCmdScroll()
		}
	}
	return m, nil
}

func (m *Model) scrollFlagsBy(delta int) {
	vis := m.flagListRows()
	total := len(m.visibleInputs)
	if vis <= 0 || total <= vis {
		m.flagScroll = 0
		return
	}
	m.flagScroll += delta
	maxScroll := total - vis
	if m.flagScroll < 0 {
		m.flagScroll = 0
	}
	if m.flagScroll > maxScroll {
		m.flagScroll = maxScroll
	}
}

func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if !m.ready || m.width < layout.HardMinTermW || m.height < layout.HardMinTermH {
		return m, nil
	}
	if msg.Button != tea.MouseLeft {
		return m, nil
	}

	m.sel.clear()
	m.selCopyNotice = ""
	m.selCopyErr = false

	bounds, ok := m.selectableRectAt(msg.X, msg.Y)
	if !ok {
		bounds = rect{}
	}
	m.sel = textSelection{
		bounds:   bounds,
		anchorX:  msg.X,
		anchorY:  msg.Y,
		endX:     msg.X,
		endY:     msg.Y,
		pressing: true,
	}
	return m, nil
}

func (m Model) handleMouseMotion(msg tea.MouseMotionMsg) (tea.Model, tea.Cmd) {
	if !m.ready || !m.sel.pressing || m.sel.bounds.w <= 0 || m.sel.bounds.h <= 0 {
		return m, nil
	}
	if msg.Button != tea.MouseLeft {
		return m, nil
	}
	cx, cy := clampToRect(msg.X, msg.Y, m.sel.bounds)
	if !m.sel.dragging && cx == m.sel.anchorX && cy == m.sel.anchorY {
		return m, nil
	}
	m.sel.endX = cx
	m.sel.endY = cy
	m.sel.dragging = true
	m.sel.active = true
	return m, nil
}

func (m Model) handleMouseRelease(msg tea.MouseReleaseMsg) (tea.Model, tea.Cmd) {
	if !m.ready || m.width < layout.HardMinTermW || m.height < layout.HardMinTermH {
		m.sel.clear()
		return m, nil
	}
	if !m.sel.pressing {
		return m, nil
	}
	m.sel.pressing = false

	if m.sel.dragging {
		cx, cy := clampToRect(msg.X, msg.Y, m.sel.bounds)
		m.sel.endX = cx
		m.sel.endY = cy
		m.sel.dragging = false
		text := extractSelectedText(m.renderScreen(), m.sel)
		if text == "" {
			m.sel.clear()
			return m, nil
		}
		return m.copySelectionText(text)
	}

	m.sel.clear()
	return m.dispatchLeftClick(msg.X, msg.Y)
}

func (m Model) dispatchLeftClick(x, y int) (tea.Model, tea.Cmd) {
	// Modals capture clicks: clicking outside dismisses them.
	if m.showHelp {
		if !m.helpModalRect().contains(x, y) {
			m.showHelp = false
		}
		return m, nil
	}
	if m.pickingTheme {
		return m.handleThemePickerClick(x, y)
	}

	// If currently editing a flag/arg, clicking the same row stays in edit mode;
	// clicking anywhere else cancels the active edit cleanly before dispatching.
	if m.editing {
		if rowIdx, ok := m.flagRowAt(x, y); ok && rowIdx == m.flagCursor {
			return m, nil
		}
		m.cancelFlagEdit()
	}

	// Blur active inline searches when clicking outside their own panel
	// (clicks inside the panel handle blurring after computing visual row offsets
	// so the visible row index never shifts off by one).
	if m.treeM.IsSearching() {
		tr := m.treeRect()
		if !tr.contains(x, y) {
			m.treeM = m.treeM.BlurSearch()
		} else if y == tr.y+2 {
			return m, nil
		}
	}
	if m.flagSearching {
		fl := m.flagsRect()
		if !fl.contains(x, y) {
			m.flagSearching = false
			m.flagSearchInput.Blur()
			m.scrollFlags()
		} else if y == fl.y+2 {
			return m, nil
		}
	}

	// Header buttons ("theme: <name>" and "?: help").
	if y == 0 {
		themeBtn, helpBtn := m.headerButtonRects()
		switch {
		case themeBtn.contains(x, y):
			m.openThemePicker()
		case helpBtn.contains(x, y):
			m.openHelp()
		}
		return m, nil
	}

	switch {
	case m.treeRect().contains(x, y):
		return m.handleTreeClick(x, y)
	case m.descRect().contains(x, y):
		m.setZone(ZoneDesc)
		return m, nil
	case m.flagsRect().contains(x, y):
		return m.handleFlagsClick(x, y)
	case m.cmdBarRect().contains(x, y):
		return m.handleCmdClick(x, y)
	}
	return m, nil
}

func (m Model) handleThemePickerClick(x, y int) (tea.Model, tea.Cmd) {
	box := m.themeModalRect()
	if !box.contains(x, y) {
		m.cancelThemePicker()
		return m, nil
	}
	// Rows start at box.y + 2 (top border + title row), up to box.y + box.h - 1 (bottom border).
	rowOffset := y - (box.y + 2)
	listH := m.themePickerListHeight()
	rightEdge := box.x + box.w - 1
	if len(m.themeNames) > listH {
		rightEdge-- // exclude scrollbar column
	}
	if rowOffset < 0 || rowOffset >= listH || x <= box.x || x >= rightEdge {
		return m, nil
	}
	idx := m.themeScroll + rowOffset
	if idx < 0 || idx >= len(m.themeNames) {
		return m, nil
	}
	if idx == m.themeCursor {
		m.confirmThemePicker()
		return m, nil
	}
	m.themeCursor = idx
	m.clampThemePickerScroll()
	m.previewSelectedTheme()
	return m, nil
}

func (m Model) handleTreeClick(x, y int) (tea.Model, tea.Cmd) {
	m.setZone(ZoneTree)
	tr := m.treeRect()
	firstRowY := tr.y + 2 // top border + title row
	if m.treeM.IsSearching() {
		firstRowY++
	}
	lastRowY := tr.y + tr.h - 1 // exclusive (bottom border)
	rightEdge := tr.x + tr.w - 1
	if listH := m.treeM.ListHeight(); listH > 0 && m.treeM.TotalCount() > listH {
		rightEdge-- // exclude scrollbar column
	}
	if y < firstRowY || y >= lastRowY || x <= tr.x || x >= rightEdge {
		if m.treeM.IsSearching() {
			m.treeM = m.treeM.BlurSearch()
		}
		return m, nil
	}
	rowOffset := y - firstRowY
	relX := x - (tr.x + 1)
	var cmd tea.Cmd
	m.treeM, cmd = m.treeM.ClickRow(rowOffset, relX)
	return m, cmd
}

// flagRowAt maps terminal coordinates (x, y) to a visibleInputs index when the
// point lands on a rendered input row inside the Flags/Arguments panel.
func (m Model) flagRowAt(x, y int) (visIdx int, ok bool) {
	fl := m.flagsRect()
	vis := m.flagListRows()
	rightEdge := fl.x + fl.w - 1
	if vis > 0 && len(m.visibleInputs) > vis {
		rightEdge-- // exclude scrollbar column
	}
	if !fl.contains(x, y) || x <= fl.x || x >= rightEdge {
		return -1, false
	}
	firstRowY := fl.y + 2 // top border + title row
	if m.flagSearching {
		firstRowY++
	}
	rowOffset := y - firstRowY
	if rowOffset < 0 || rowOffset >= vis {
		return -1, false
	}
	idx := m.flagScroll + rowOffset
	if idx < 0 || idx >= len(m.visibleInputs) {
		return -1, false
	}
	return idx, true
}

func (m Model) handleFlagsClick(x, y int) (tea.Model, tea.Cmd) {
	if !m.zoneActive(ZoneFlags) {
		return m, nil
	}
	wasInFlags := m.zone == ZoneFlags
	m.setZone(ZoneFlags)

	// Compute visual row before blurring flagSearching so the 1-row search bar
	// offset matches what was rendered on screen when the user clicked.
	visIdx, ok := m.flagRowAt(x, y)
	if m.flagSearching {
		m.flagSearching = false
		m.flagSearchInput.Blur()
	}
	if !ok {
		m.scrollFlags()
		return m, nil
	}
	wasCursor := wasInFlags && m.flagCursor == visIdx
	m.flagCursor = visIdx
	m.scrollFlags()
	m.syncDescViewport()

	rawIdx, found := m.rawInputIndex(visIdx)
	if !found {
		return m, nil
	}
	fi, argIdx := m.inputAt(rawIdx)
	// Single click on a boolean flag toggles it immediately (checkbox feel).
	if argIdx < 0 && fi.Flag().Type == "bool" {
		m.toggleBool(rawIdx - len(m.argInputs))
		return m, nil
	}
	// Clicking an already-focused non-bool row starts inline editing.
	if wasCursor {
		m.editing = true
		fi = fi.Focus()
		m.setInputAt(rawIdx, fi)
		return m, m.maybeLoadSuggestions(fi, argIdx)
	}
	return m, nil
}

func (m Model) handleCmdClick(x, y int) (tea.Model, tea.Cmd) {
	m.setZone(ZoneCommand)
	if m.built != nil && m.copyPillRect().contains(x, y) {
		return m.triggerCopy()
	}
	return m, nil
}
