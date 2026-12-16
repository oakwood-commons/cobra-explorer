package flaginput

import (
	tea "charm.land/bubbletea/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// Choice handles flags with a fixed set of valid values.
type Choice struct {
	flag     tree.FlagInfo
	arg      *tree.ArgInfo // non-nil when rendering a positional argument slot
	style    rowStyle
	options  []string
	selected int // index into options; -1 = none selected
	focused  bool
}

// NewChoice creates a choice/enum flag input.
func NewChoice(f tree.FlagInfo) FlagInput {
	return &Choice{
		flag:     f,
		options:  f.ValidValues,
		selected: -1,
	}
}

func (c *Choice) Flag() tree.FlagInfo { return c.flag }
func (c *Choice) IsFocused() bool     { return c.focused }

func (c *Choice) Value() string {
	if c.selected < 0 || c.selected >= len(c.options) {
		return ""
	}
	return c.options[c.selected]
}

func (c *Choice) SetValue(v string) FlagInput {
	for i, opt := range c.options {
		if opt == v {
			c.selected = i
			return c
		}
	}
	c.selected = -1
	return c
}

func (c *Choice) Focus() FlagInput {
	c.focused = true
	return c
}

func (c *Choice) Blur() FlagInput {
	c.focused = false
	return c
}

func (c *Choice) HandleKey(msg tea.KeyPressMsg) FlagInput {
	switch msg.String() {
	case "up", "k":
		if c.selected > 0 {
			c.selected--
		}
	case "down", "j":
		if c.selected < len(c.options)-1 {
			c.selected++
		} else if c.selected < 0 && len(c.options) > 0 {
			c.selected = 0
		}
	case "backspace", "delete", "ctrl+u":
		c.selected = -1
	}
	return c
}

func (c *Choice) Validate() error { return nil }

func (c *Choice) applyRowStyle(rs rowStyle) { c.style = rs }

func (c *Choice) labelWidthNeeded() int {
	return argLabelWidthNeeded(c.arg, c.flag.Name)
}

func (c *Choice) Render(isCursor, isEditing bool, maxWidth int) string {
	f := c.flag

	var label string
	if c.arg != nil {
		label = c.style.formatArg(*c.arg)
	} else {
		label = c.style.formatFlag(f)
	}

	explicit := c.Value()
	val := explicit
	if val == "" && f.DefValue != "" {
		val = f.DefValue
	}

	var valueDisplay string
	switch {
	case isEditing:
		valueDisplay = "[" + val + " v]"
		if c.style.themed {
			valueDisplay = c.style.theme.Subheading.Render(valueDisplay)
		}
	case val != "":
		valueDisplay = "[" + val + "]"
	default:
		valueDisplay = "[        v]"
	}

	return c.style.renderRow(isCursor, isEditing, f.Required, explicit != "", label, valueDisplay, maxWidth)
}
