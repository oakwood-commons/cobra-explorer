package model

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/oakwood-commons/cobra-explorer/internal/clipboard"
)

// selectionCopyResultMsg delivers the outcome of an asynchronous clipboard
// write triggered when the user finishes a drag-selection.
type selectionCopyResultMsg struct {
	text string
	err  error
}

// textSelection tracks an in-app click-and-drag text highlight clamped to the
// inner content area of the panel where the drag started.
type textSelection struct {
	bounds   rect
	anchorX  int
	anchorY  int
	endX     int
	endY     int
	pressing bool
	dragging bool
	active   bool
}

func (s *textSelection) clear() {
	*s = textSelection{}
}

// normalized returns the inclusive start (sx, sy) and end (ex, ey) cell
// coordinates ordered top-to-bottom, left-to-right.
func (s textSelection) normalized() (sx, sy, ex, ey int) {
	if s.anchorY < s.endY || (s.anchorY == s.endY && s.anchorX <= s.endX) {
		return s.anchorX, s.anchorY, s.endX, s.endY
	}
	return s.endX, s.endY, s.anchorX, s.anchorY
}

// rowSpan returns the inclusive [colStart, colEnd] screen column range covered
// by the selection on row y, or ok=false if row y is outside the selection.
func (s textSelection) rowSpan(y int) (colStart, colEnd int, ok bool) {
	if !s.active || s.bounds.w <= 0 || s.bounds.h <= 0 {
		return 0, 0, false
	}
	sx, sy, ex, ey := s.normalized()
	if y < sy || y > ey {
		return 0, 0, false
	}
	minX := s.bounds.x
	maxX := s.bounds.x + s.bounds.w - 1
	switch {
	case sy == ey:
		return sx, ex, true
	case y == sy:
		return sx, maxX, true
	case y == ey:
		return minX, ex, true
	default:
		return minX, maxX, true
	}
}

func clampToRect(x, y int, r rect) (cx, cy int) {
	cx, cy = x, y
	if cx < r.x {
		cx = r.x
	}
	if maxX := r.x + r.w - 1; cx > maxX {
		cx = maxX
	}
	if cy < r.y {
		cy = r.y
	}
	if maxY := r.y + r.h - 1; cy > maxY {
		cy = maxY
	}
	return cx, cy
}

// selectableRectAt returns the inner content rectangle for whichever panel (or
// open Help modal) contains (x, y), excluding borders, title rows, scrollbars,
// and the Command Bar [Copy] pill so dragging never grabs UI chrome.
func (m Model) selectableRectAt(x, y int) (rect, bool) {
	if m.pickingTheme {
		return rect{}, false
	}
	if m.showHelp {
		box := m.helpModalRect()
		w := box.w - 2
		if m.helpVP.TotalLineCount() > m.helpVP.Height() && m.helpVP.Height() > 0 {
			w--
		}
		r := rect{x: box.x + 1, y: box.y + 2, w: w, h: box.h - 3}
		return r, r.contains(x, y)
	}

	// Tree inner content (below title + optional search bar, excluding scrollbar).
	if tr := m.treeRect(); tr.contains(x, y) {
		topY := tr.y + 2
		if m.treeM.IsSearching() {
			topY++
		}
		w := m.ly.TreeInnerW
		if listH := m.treeM.ListHeight(); listH > 0 && m.treeM.TotalCount() > listH {
			w--
		}
		r := rect{x: tr.x + 1, y: topY, w: w, h: tr.y + tr.h - 1 - topY}
		return r, r.contains(x, y)
	}

	// Description inner content (below title, excluding scrollbar).
	if ds := m.descRect(); ds.contains(x, y) {
		w := m.ly.DescInnerW
		if m.descVP.TotalLineCount() > m.descVP.Height() && m.descVP.Height() > 0 {
			w--
		}
		r := rect{x: ds.x + 1, y: ds.y + 2, w: w, h: ds.h - 3}
		return r, r.contains(x, y)
	}

	// Flags / Args inner content (below title + optional search bar, excluding scrollbar).
	if fl := m.flagsRect(); fl.contains(x, y) {
		topY := fl.y + 2
		if m.flagSearching {
			topY++
		}
		w := m.ly.FlagsInnerW
		if vis := m.flagListRows(); vis > 0 && len(m.visibleInputs) > vis {
			w--
		}
		r := rect{x: fl.x + 1, y: topY, w: w, h: fl.y + fl.h - 1 - topY}
		return r, r.contains(x, y)
	}

	// Command Bar inner content (excluding the right-aligned [Copy] pill / badge).
	if cb := m.cmdBarRect(); cb.contains(x, y) {
		w := m.ly.CmdBarInnerW - m.cmdRightPillWidth()
		r := rect{x: cb.x + 1, y: cb.y + 1, w: w, h: 1}
		return r, r.contains(x, y)
	}

	return rect{}, false
}

// applySelectionHighlight paints the selected cell spans of screen with style,
// preserving ANSI styling on both sides of each selected slice.
func applySelectionHighlight(screen string, sel textSelection, style lipgloss.Style) string {
	if !sel.active {
		return screen
	}
	lines := strings.Split(screen, "\n")
	_, sy, _, ey := sel.normalized()
	if sy < 0 {
		sy = 0
	}
	if ey >= len(lines) {
		ey = len(lines) - 1
	}
	for y := sy; y <= ey; y++ {
		colStart, colEnd, ok := sel.rowSpan(y)
		if !ok {
			continue
		}
		line := lines[y]
		totalW := lipgloss.Width(line)
		if colStart >= totalW {
			continue
		}
		endExcl := colEnd + 1
		if endExcl > totalW {
			endExcl = totalW
		}
		before := ansi.Cut(line, 0, colStart)
		mid := ansi.Strip(ansi.Cut(line, colStart, endExcl))
		after := ansi.Cut(line, endExcl, totalW)
		lines[y] = before + style.Render(mid) + after
	}
	return strings.Join(lines, "\n")
}

// extractSelectedText returns the plain text covered by sel from a rendered
// screen frame, trimming trailing panel-padding spaces per line.
func extractSelectedText(screen string, sel textSelection) string {
	if !sel.active {
		return ""
	}
	lines := strings.Split(screen, "\n")
	_, sy, _, ey := sel.normalized()
	if sy < 0 {
		sy = 0
	}
	if ey >= len(lines) {
		ey = len(lines) - 1
	}
	if sy > ey {
		return ""
	}
	out := make([]string, 0, ey-sy+1)
	for y := sy; y <= ey; y++ {
		colStart, colEnd, ok := sel.rowSpan(y)
		if !ok {
			continue
		}
		line := lines[y]
		totalW := lipgloss.Width(line)
		if colStart >= totalW {
			out = append(out, "")
			continue
		}
		endExcl := colEnd + 1
		if endExcl > totalW {
			endExcl = totalW
		}
		plain := ansi.Strip(ansi.Cut(line, colStart, endExcl))
		out = append(out, strings.TrimRight(plain, " "))
	}
	joined := strings.Join(out, "\n")
	if strings.TrimSpace(joined) == "" {
		return ""
	}
	return joined
}

func (m Model) copySelectionText(text string) (tea.Model, tea.Cmd) {
	if !m.clip.Available() {
		m.selCopyNotice = "Selection sent (OSC 52)"
		m.selCopyErr = false
		return m, tea.SetClipboard(text)
	}
	clip := m.clip
	return m, func() tea.Msg {
		return selectionCopyResultMsg{
			text: text,
			err:  clip.Write(text),
		}
	}
}

func (m Model) handleSelectionCopyResult(msg selectionCopyResultMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.err == nil:
		m.selCopyNotice = "✓ Selection copied"
		m.selCopyErr = false
	case errors.Is(msg.err, clipboard.ErrUnavailable):
		m.selCopyNotice = "Selection sent (OSC 52)"
		m.selCopyErr = false
	default:
		m.selCopyNotice = "✗ Copy failed (OSC 52)"
		m.selCopyErr = true
	}
	return m, tea.SetClipboard(msg.text)
}
