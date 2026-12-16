package flaginput

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// Toggle handles boolean flags.
type Toggle struct {
	flag  tree.FlagInfo
	style rowStyle
	value bool
}

// NewToggle creates a boolean flag toggle.
func NewToggle(f tree.FlagInfo) FlagInput {
	return &Toggle{
		flag:  f,
		value: f.DefValue == "true",
	}
}

func (t *Toggle) Flag() tree.FlagInfo { return t.flag }
func (t *Toggle) IsFocused() bool     { return false }

func (t *Toggle) Value() string {
	if t.value {
		return "true"
	}
	if t.flag.DefValue == "true" {
		return "false"
	}
	return ""
}

func (t *Toggle) SetValue(v string) FlagInput {
	switch v {
	case "true":
		t.value = true
	case "false":
		t.value = false
	default:
		t.value = t.flag.DefValue == "true"
	}
	return t
}

func (t *Toggle) Focus() FlagInput { return t }
func (t *Toggle) Blur() FlagInput  { return t }

func (t *Toggle) HandleKey(msg tea.KeyPressMsg) FlagInput {
	if msg.String() == "space" || msg.String() == "enter" {
		t.value = !t.value
	}
	return t
}

func (t *Toggle) Validate() error { return nil }

func (t *Toggle) applyRowStyle(rs rowStyle) { t.style = rs }

func (t *Toggle) labelWidthNeeded() int { return lipgloss.Width(t.flag.Name) }

func (t *Toggle) Render(isCursor, _ bool, maxWidth int) string {
	f := t.flag

	label := t.style.formatFlag(f)

	check := "[ ]"
	if t.value {
		check = "[x]"
	}

	isOverridden := (f.DefValue == "true" && !t.value) || (f.DefValue != "true" && t.value)
	return t.style.renderRow(isCursor, false, f.Required, isOverridden, label, check, maxWidth)
}
