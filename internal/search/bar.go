package search

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/theme"
)

// NewInput creates a themed inline search textinput for panel filter prompts.
func NewInput(placeholder string, th theme.Theme) textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = placeholder
	ti.SetVirtualCursor(true)
	ti.KeyMap.Paste.SetEnabled(false)
	ApplyTheme(&ti, th)
	return ti
}

// ApplyTheme updates the colors of an existing search textinput to match th.
func ApplyTheme(ti *textinput.Model, th theme.Theme) {
	st := textinput.StyleState{
		Text:        th.Body,
		Placeholder: th.Dim,
		Suggestion:  th.Dim,
		Prompt:      th.SearchPrompt,
	}
	ti.SetStyles(textinput.Styles{
		Focused: st,
		Blurred: st,
		Cursor: textinput.CursorStyle{
			Color: th.Subheading.GetForeground(),
			Shape: tea.CursorBlock,
			Blink: false,
		},
	})
}

// RenderBar renders a 1-row themed "/ <input>" search prompt fitted to width.
func RenderBar(ti textinput.Model, width int, th theme.Theme) string {
	if width > 0 {
		// "/ " prompt (2 cols) + 1 trailing cursor col in bubbles textinput.
		innerW := width - 3
		if innerW < 1 {
			innerW = 1
		}
		ti.SetWidth(innerW)
		ti.SetCursor(ti.Position())
	}
	row := th.SearchPrompt.Render("/ ") + ti.View()
	if width > 0 {
		return th.Whitespace.Width(width).MaxWidth(width).Render(row)
	}
	return row
}
