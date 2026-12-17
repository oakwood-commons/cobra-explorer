package model

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/oakwood-commons/cobra-explorer/internal/scrollbar"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
)

var builtinThemeDescriptions = map[string]string{
	"dark":           "Default dark theme",
	"night":          "Darker near-black theme",
	"light":          "Light background theme",
	"dracula":        "Dracula color scheme",
	"nord":           "Nord color scheme",
	"terminal":       "Transparent (dark terminal)",
	"terminal-light": "Transparent (light terminal)",
}

func (m *Model) openThemePicker() {
	names := theme.Names()
	if len(names) == 0 {
		return
	}
	m.preTheme = m.theme
	m.preThemeSet = m.themeSet
	m.themeNames = names
	m.themeCursor = 0
	for i, name := range names {
		if name == m.theme.Name {
			m.themeCursor = i
			break
		}
	}
	m.themeScroll = 0
	m.pickingTheme = true
	m.clampThemePickerScroll()
}

func (m Model) handleThemePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "t", "q":
		m.cancelThemePicker()
		return m, nil
	case "enter":
		m.confirmThemePicker()
		return m, nil
	case "j", "down":
		if m.themeCursor < len(m.themeNames)-1 {
			m.themeCursor++
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		}
	case "k", "up":
		if m.themeCursor > 0 {
			m.themeCursor--
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		}
	case "g", "home":
		if m.themeCursor != 0 {
			m.themeCursor = 0
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		}
	case "G", "end":
		if last := len(m.themeNames) - 1; last >= 0 && m.themeCursor != last {
			m.themeCursor = last
			m.clampThemePickerScroll()
			m.previewSelectedTheme()
		}
	}
	return m, nil
}

func (m *Model) confirmThemePicker() {
	m.previewSelectedTheme()
	m.themeSet = true
	m.pickingTheme = false
}

func (m *Model) cancelThemePicker() {
	m.pickingTheme = false
	m.applyTheme(m.preTheme)
	m.themeSet = m.preThemeSet
}

func (m *Model) previewSelectedTheme() {
	if m.themeCursor < 0 || m.themeCursor >= len(m.themeNames) {
		return
	}
	if th, ok := theme.Get(m.themeNames[m.themeCursor]); ok {
		m.applyTheme(th)
	}
}

func (m Model) themeModalSize() (outerW, outerH int) {
	outerW = m.width - 4
	if outerW > 54 {
		outerW = 54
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

	// Top border (1) + title row (1) + theme rows + bottom border (1).
	wantH := len(m.themeNames) + 3
	maxH := m.height - 4
	if maxH < 6 {
		maxH = m.height - 2
	}
	if maxH > m.height {
		maxH = m.height
	}
	outerH = wantH
	if outerH > maxH {
		outerH = maxH
	}
	if outerH < 4 {
		outerH = 4
	}
	return outerW, outerH
}

func (m Model) themePickerListHeight() int {
	_, outerH := m.themeModalSize()
	h := outerH - 3 // top border + title row + bottom border
	if h < 1 {
		return 1
	}
	return h
}

func (m *Model) clampThemePickerScroll() {
	vis := m.themePickerListHeight()
	if m.themeCursor < m.themeScroll {
		m.themeScroll = m.themeCursor
	}
	if m.themeCursor >= m.themeScroll+vis {
		m.themeScroll = m.themeCursor - vis + 1
	}
	maxScroll := len(m.themeNames) - vis
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.themeScroll > maxScroll {
		m.themeScroll = maxScroll
	}
	if m.themeScroll < 0 {
		m.themeScroll = 0
	}
}

func (m Model) renderThemeOverlay(base string) string {
	outerW, outerH := m.themeModalSize()
	innerW := outerW - 2
	listH := m.themePickerListHeight()
	if innerW < 1 || listH < 1 {
		return base
	}

	total := len(m.themeNames)
	hasScroll := total > listH
	rowW := innerW
	if hasScroll && rowW > 1 {
		rowW--
	}

	nameCol := 14
	for _, n := range m.themeNames {
		if w := lipgloss.Width(n); w > nameCol {
			nameCol = w
		}
	}
	showDesc := rowW >= nameCol+14

	end := m.themeScroll + listH
	if end > total {
		end = total
	}

	rows := make([]string, 0, listH)
	for i := m.themeScroll; i < end; i++ {
		name := m.themeNames[i]
		mark := " "
		if name == m.preTheme.Name {
			mark = "✓"
		}
		desc := builtinThemeDescriptions[name]

		if i == m.themeCursor {
			var plain string
			if showDesc && desc != "" {
				plain = fmt.Sprintf("> %s %-*s  %s", mark, nameCol, name, desc)
			} else {
				plain = fmt.Sprintf("> %s %s", mark, name)
			}
			if lipgloss.Width(plain) > rowW {
				plain = ansi.Truncate(plain, rowW, "")
			}
			if pad := rowW - lipgloss.Width(plain); pad > 0 {
				plain += strings.Repeat(" ", pad)
			}
			rows = append(rows, m.theme.TreeCursor.Render(plain))
			continue
		}

		prefix := m.theme.Whitespace.Render("  ")
		markStr := m.theme.Whitespace.Render(" ")
		if mark == "✓" {
			markStr = m.theme.Success.Render("✓")
		}
		var line string
		if showDesc && desc != "" {
			paddedName := fmt.Sprintf("%-*s", nameCol, name)
			line = prefix + markStr + m.theme.Whitespace.Render(" ") +
				m.theme.TreeNormal.Render(paddedName) +
				m.theme.Whitespace.Render("  ") +
				m.theme.Dim.Render(desc)
		} else {
			line = prefix + markStr + m.theme.Whitespace.Render(" ") +
				m.theme.TreeNormal.Render(name)
		}
		rows = append(rows, m.padModalLine(line, rowW))
	}

	body := strings.Join(rows, "\n")
	if hasScroll {
		bar := scrollbar.Render(listH, total, m.themeScroll, m.theme.Scrollbar)
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, bar)
	}

	hint := "Enter: apply  Esc: cancel"
	if innerW < 38 {
		hint = "Esc: cancel"
	}
	return m.renderCenteredModal(base, "Select Theme", hint, body, outerW, outerH)
}
