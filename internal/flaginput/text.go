package flaginput

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// TextInput handles string, int, float, duration, and other text-based flags
// using bubbles/v2 textinput for rune-safe editing, word motion, bracketed
// paste, horizontal scrolling, and inline suggestions.
type TextInput struct {
	flag      tree.FlagInfo
	validator Validator
	arg       *tree.ArgInfo // non-nil when rendering a positional argument slot
	style     rowStyle
	value     string
	input     textinput.Model
	focused   bool
}

// NewTextInput creates a text-based flag input.
func NewTextInput(f tree.FlagInfo, v Validator) FlagInput {
	return newTextInput(f, v)
}

func newTextInput(f tree.FlagInfo, v Validator) *TextInput {
	ti := newEmbeddedTextInput()
	return &TextInput{
		flag:      f,
		validator: v,
		input:     ti,
	}
}

func newEmbeddedTextInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.SetVirtualCursor(true)
	ti.ShowSuggestions = true
	// Keep Tab free for Model.handleFlagEdit (confirm); suggestions can be
	// accepted via Right arrow at end of input or Ctrl+Space. Disable bubbles'
	// built-in Ctrl+V paste command because HandleKey does not dispatch tea.Cmd;
	// terminal bracketed paste still arrives via tea.PasteMsg -> HandlePaste.
	ti.KeyMap.AcceptSuggestion = key.NewBinding(key.WithKeys("ctrl+space"))
	ti.KeyMap.Paste.SetEnabled(false)
	return ti
}

func (t *TextInput) Flag() tree.FlagInfo { return t.flag }
func (t *TextInput) Value() string       { return t.value }
func (t *TextInput) IsFocused() bool     { return t.focused }

func (t *TextInput) SetValue(v string) FlagInput {
	t.value = v
	t.input.SetValue(v)
	return t
}

// SetSuggestions configures inline autocomplete suggestions shown as ghost
// text while editing without restricting free-text input.
func (t *TextInput) SetSuggestions(suggestions []string) {
	t.input.SetSuggestions(suggestions)
}

func (t *TextInput) Focus() FlagInput {
	t.focused = true
	t.input.SetValue(t.value)
	t.input.CursorEnd()
	_ = t.input.Focus()
	return t
}

func (t *TextInput) Blur() FlagInput {
	t.value = t.input.Value()
	t.input.Blur()
	t.focused = false
	return t
}

func (t *TextInput) HandleKey(msg tea.KeyPressMsg) FlagInput {
	// Accept an active inline suggestion when pressing Right at end of buffer
	// (matching fish / zsh-autosuggestions ergonomics).
	if msg.String() == "right" && t.input.Position() == len([]rune(t.input.Value())) {
		if sug := t.input.CurrentSuggestion(); sug != "" && sug != t.input.Value() {
			t.input.SetValue(sug)
			t.input.CursorEnd()
			return t
		}
	}
	t.input, _ = t.input.Update(msg)
	return t
}

// HandlePaste forwards bracketed paste messages to the embedded text input.
func (t *TextInput) HandlePaste(msg tea.PasteMsg) FlagInput {
	t.input, _ = t.input.Update(msg)
	return t
}

func (t *TextInput) Validate() error {
	if t.validator == nil {
		return nil
	}
	if t.focused {
		return t.validator(t.input.Value())
	}
	return t.validator(t.value)
}

func (t *TextInput) applyRowStyle(rs rowStyle) {
	t.style = rs
	if rs.themed {
		t.input.SetStyles(textInputStylesFromTheme(rs.theme))
	}
}

func (t *TextInput) labelWidthNeeded() int {
	return argLabelWidthNeeded(t.arg, t.flag.Name)
}

func (t *TextInput) Render(isCursor, isEditing bool, maxWidth int) string {
	f := t.flag

	var label string
	if t.arg != nil {
		label = t.style.formatArg(*t.arg)
	} else {
		label = t.style.formatFlag(f)
	}

	var valueDisplay string
	valueIsSet := false
	switch {
	case isEditing:
		// Work on a local value copy so Render stays pure.
		ti := t.input
		if maxWidth > 0 {
			// Overhead outside brackets: cursor(2) + label + reqMark(1) + space(1).
			// Inside brackets: 2 bracket cols + 1 trailing cursor col in bubbles.
			innerW := maxWidth - lipgloss.Width(label) - 4 - 3
			if innerW < 1 {
				innerW = 1
			}
			ti.SetWidth(innerW)
			ti.SetCursor(ti.Position())
		}
		if t.style.themed {
			valueDisplay = t.style.theme.Subheading.Render("[") + ti.View() + t.style.theme.Subheading.Render("]")
		} else {
			valueDisplay = "[" + ti.View() + "]"
		}
	case t.value != "":
		valueDisplay = "[" + t.value + "]"
		valueIsSet = true
	case f.DefValue != "" && f.DefValue != "0" && f.DefValue != "false" && f.DefValue != "[]":
		valueDisplay = "[" + f.DefValue + "]"
	default:
		valueDisplay = "[        ]"
	}

	return t.style.renderRow(isCursor, isEditing, f.Required, valueIsSet, label, valueDisplay, maxWidth)
}
