package model

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/oakwood-commons/cobra-explorer/internal/scrollbar"
)

type helpEntry struct {
	keys string
	desc string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

var helpSections = []helpSection{
	{
		title: "Global",
		entries: []helpEntry{
			{"Tab / Shift+Tab", "Cycle focus forward / backward between panels"},
			{"t", "Open the color theme picker (live preview)"},
			{"?", "Toggle this keyboard shortcuts help overlay"},
			{"q / Ctrl+C", "Quit without emitting a command"},
		},
	},
	{
		title: "Commands Tree",
		entries: []helpEntry{
			{"↑/k, ↓/j", "Move between commands"},
			{"→/l, ←/h", "Expand / collapse (or jump to parent)"},
			{"Home / End", "Jump to first / last command"},
			{"Enter", "Select runnable command (or expand group)"},
			{"/", "Fuzzy-search commands (Enter applies, Esc cancels/clears)"},
			{"Esc", "Clear active command search"},
		},
	},
	{
		title: "Description / Details",
		entries: []helpEntry{
			{"↑/k, ↓/j", "Scroll line up / down"},
			{"u / d", "Scroll half-page up / down"},
		},
	},
	{
		title: "Flags & Arguments",
		entries: []helpEntry{
			{"↑/k, ↓/j", "Move between positional arguments and flags"},
			{"Enter", "Toggle bool, or edit focused argument / flag"},
			{"Space", "Toggle bool flag"},
			{"+ / -", "Increment / decrement count flag"},
			{"/", "Fuzzy-search arguments and flags"},
			{"i", "Toggle inherited global flags (persists across commands)"},
			{"r", "Toggle required-only (*) inputs (resets on switch)"},
			{"Esc", "Clear active search first, then i/r filters"},
			{"PgUp/Ctrl+U, PgDn/Ctrl+D", "Scroll long detail text"},
		},
	},
	{
		title: "Editing a Flag / Argument",
		entries: []helpEntry{
			{"Enter / Tab", "Validate and commit the value"},
			{"Esc", "Cancel and restore the previous value"},
			{"→ (at end) / ↑/↓", "Accept / cycle async completion suggestions"},
			{"Alt+←/→, Ctrl+W, Ctrl+U", "Word motion, delete word, clear before cursor"},
			{", (stringSlice)", "Commit current item and start another"},
			{"Alt+Enter / Ctrl+N", "Commit stringArray item (commas stay literal)"},
			{"Backspace / Delete", "Clear selected choice enum value"},
		},
	},
	{
		title: "Command Bar",
		entries: []helpEntry{
			{"Enter", "Emit assembled command to stdout & exit"},
			{"c", "Copy command to clipboard (native + OSC 52)"},
			{"←/h, →/l", "Scroll a long command horizontally"},
			{"Home/0, End/$", "Jump to start / end of command"},
		},
	},
	{
		title: "Mouse",
		entries: []helpEntry{
			{"Click panel", "Focus Commands, Description, Flags, or Command Bar"},
			{"Click command", "Select runnable command or toggle group expand/collapse"},
			{"Click flag / arg", "Focus input, toggle bool immediately, or click again to edit"},
			{"Click [Copy]", "Copy the assembled command (or re-copy on status badge)"},
			{"Click header badges", "Open Theme Picker (theme: ...) or Help (?: help)"},
			{"Scroll wheel", "Scroll hovered panel, Command Bar, or open modal"},
			{"Click & drag", "Highlight and auto-copy text inside any panel or Help modal"},
		},
	},
}

func (m *Model) openHelp() {
	m.showHelp = true
	m.syncHelpViewport()
	m.helpVP.GotoTop()
}

func (m Model) handleHelp(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "?", "esc", "enter", "q":
		m.showHelp = false
	case "j", "down":
		m.helpVP.ScrollDown(1)
	case "k", "up":
		m.helpVP.ScrollUp(1)
	case "d", "pgdown", "ctrl+d", "space":
		m.helpVP.HalfPageDown()
	case "u", "pgup", "ctrl+u":
		m.helpVP.HalfPageUp()
	case "g", "home":
		m.helpVP.GotoTop()
	case "G", "end":
		m.helpVP.GotoBottom()
	}
	return m, nil
}

// helpModalSize returns the outer dimensions (including 2-cell border) of the
// centered help overlay, clamped cleanly inside the current terminal size
// (View guards against terminals smaller than layout.HardMinTermW x HardMinTermH).
func (m Model) helpModalSize() (outerW, outerH int) {
	outerW = m.width - 4
	if outerW > 78 {
		outerW = 78
	}
	if outerW < 26 {
		outerW = m.width
	}
	if outerW > m.width {
		outerW = m.width
	}
	if outerW < 4 {
		outerW = 4
	}

	outerH = m.height - 4
	if outerH > 32 {
		outerH = 32
	}
	if outerH < 8 {
		outerH = m.height - 2
	}
	if outerH > m.height {
		outerH = m.height
	}
	if outerH < 4 {
		outerH = 4
	}
	return outerW, outerH
}

func (m *Model) syncHelpViewport() {
	outerW, outerH := m.helpModalSize()
	innerW := outerW - 2
	innerH := outerH - 2
	if innerW < 1 {
		innerW = 1
	}
	vpH := innerH - 1 // subtract modal title row
	if vpH < 1 {
		vpH = 1
	}
	vpW := innerW - 1 // reserve 1 col for scrollbar
	if vpW < 1 {
		vpW = 1
	}

	m.helpVP.Style = m.theme.Body
	m.helpVP.SetWidth(vpW)
	m.helpVP.SetHeight(vpH)
	m.helpVP.SetContent(m.buildHelpContent(vpW))
}

// padModalLine truncates s if wider than width and pads any remaining trailing
// columns with the active theme's Whitespace background so bubbles viewport and
// lipgloss.JoinHorizontal never leave unstyled terminal-default cells inside a
// modal overlay.
func (m Model) padModalLine(s string, width int) string {
	if width <= 0 {
		return s
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "")
		w = lipgloss.Width(s)
	}
	if pad := width - w; pad > 0 {
		s += m.theme.Whitespace.Render(strings.Repeat(" ", pad))
	}
	return s
}

func (m Model) buildHelpContent(width int) string {
	var sb strings.Builder
	compact := width < 48
	keyCol := 25
	if compact {
		keyCol = 0
	}
	blankRow := m.theme.Whitespace.Render(strings.Repeat(" ", max(width, 0)))

	for si, sec := range helpSections {
		if si > 0 {
			sb.WriteString(blankRow + "\n")
		}
		sb.WriteString(m.padModalLine(m.theme.Subheading.Render(sec.title), width) + "\n")
		for _, e := range sec.entries {
			if compact {
				line := fmt.Sprintf("  %s: %s", e.keys, e.desc)
				for _, wl := range strings.Split(lipgloss.Wrap(line, width, ""), "\n") {
					sb.WriteString(m.padModalLine(m.theme.Body.Render(wl), width) + "\n")
				}
				continue
			}
			paddedKey := fmt.Sprintf("  %-*s", keyCol, e.keys)
			descW := width - lipgloss.Width(paddedKey) - 1
			if descW < 10 {
				descW = 10
			}
			wrapped := strings.Split(lipgloss.Wrap(e.desc, descW, ""), "\n")
			sep := m.theme.Whitespace.Render(" ")
			row0 := m.theme.Heading.Render(paddedKey) + sep + m.theme.Body.Render(wrapped[0])
			sb.WriteString(m.padModalLine(row0, width) + "\n")
			indent := m.theme.Whitespace.Render(strings.Repeat(" ", lipgloss.Width(paddedKey)+1))
			for _, cont := range wrapped[1:] {
				sb.WriteString(m.padModalLine(indent+m.theme.Body.Render(cont), width) + "\n")
			}
		}
	}
	return strings.TrimSuffix(sb.String(), "\n")
}

func (m Model) renderHelpOverlay(base string) string {
	outerW, outerH := m.helpModalSize()
	innerW := outerW - 2
	innerH := outerH - 2
	if innerW < 1 || innerH < 1 {
		return base
	}

	body := m.helpVP.View()
	if m.helpVP.TotalLineCount() > m.helpVP.Height() && m.helpVP.Height() > 0 {
		bar := scrollbar.Render(m.helpVP.Height(), m.helpVP.TotalLineCount(), m.helpVP.YOffset(), m.theme.Scrollbar)
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, bar)
	} else if innerW > m.helpVP.Width() {
		// Fill the unused scrollbar column with themed whitespace so the right
		// edge never shows unstyled cells when all lines fit without scrolling.
		bodyLines := strings.Split(body, "\n")
		for i, ln := range bodyLines {
			bodyLines[i] = m.padModalLine(ln, innerW)
		}
		body = strings.Join(bodyLines, "\n")
	}

	return m.renderCenteredModal(base, "Keyboard Shortcuts", "Esc/?: close", body, outerW, outerH)
}

// renderCenteredModal frames title + body inside a focused bordered panel and
// composites it centered over base using Lipgloss v2 layers.
func (m Model) renderCenteredModal(base, title, hint, body string, outerW, outerH int) string {
	innerW := outerW - 2
	innerH := outerH - 2
	if innerW < 1 || innerH < 1 {
		return base
	}

	titleLeft := m.theme.Subheading.Render(title)
	titleHint := m.theme.Dim.Render(hint)
	titleLine := titleLeft
	if hint != "" {
		if gap := innerW - lipgloss.Width(titleLeft) - lipgloss.Width(titleHint); gap >= 2 {
			titleLine = titleLeft + m.theme.Whitespace.Render(strings.Repeat(" ", gap)) + titleHint
		}
	}
	titleLine = m.padModalLine(titleLine, innerW)

	// Pad every body row to innerW so every cell inside the modal box carries
	// the active theme background cleanly.
	bodyLines := strings.Split(body, "\n")
	bodyH := innerH - 1
	if len(bodyLines) > bodyH {
		bodyLines = bodyLines[:bodyH]
	}
	for i, ln := range bodyLines {
		bodyLines[i] = m.padModalLine(ln, innerW)
	}
	for len(bodyLines) < bodyH {
		bodyLines = append(bodyLines, m.theme.Whitespace.Render(strings.Repeat(" ", innerW)))
	}

	modal := m.borderedPanel(true, innerW, innerH, titleLine+"\n"+strings.Join(bodyLines, "\n"))

	x := (m.width - outerW) / 2
	if x < 0 {
		x = 0
	}
	y := (m.height - outerH) / 2
	if y < 0 {
		y = 0
	}

	baseLayer := lipgloss.NewLayer(base).X(0).Y(0).Z(0)
	modalLayer := lipgloss.NewLayer(modal).X(x).Y(y).Z(1)
	return lipgloss.NewCompositor(baseLayer, modalLayer).Render()
}
