package flaginput

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// Stepper handles count/int flags with increment/decrement.
type Stepper struct {
	flag    tree.FlagInfo
	style   rowStyle
	value   int
	focused bool
}

// NewStepper creates a stepper flag input.
func NewStepper(f tree.FlagInfo) FlagInput {
	v, _ := strconv.Atoi(f.DefValue)
	return &Stepper{
		flag:  f,
		value: v,
	}
}

func (s *Stepper) Flag() tree.FlagInfo { return s.flag }
func (s *Stepper) IsFocused() bool     { return s.focused }

func (s *Stepper) Value() string {
	if s.value == 0 {
		return ""
	}
	return strconv.Itoa(s.value)
}

func (s *Stepper) SetValue(v string) FlagInput {
	n, _ := strconv.Atoi(v)
	s.value = n
	return s
}

func (s *Stepper) Focus() FlagInput {
	s.focused = true
	return s
}

func (s *Stepper) Blur() FlagInput {
	s.focused = false
	return s
}

func (s *Stepper) HandleKey(msg tea.KeyPressMsg) FlagInput {
	switch msg.String() {
	case "up", "k", "+":
		s.value++
	case "down", "j", "-":
		if s.value > 0 {
			s.value--
		}
	}
	return s
}

func (s *Stepper) Validate() error { return nil }

func (s *Stepper) applyRowStyle(rs rowStyle) { s.style = rs }

func (s *Stepper) labelWidthNeeded() int { return lipgloss.Width(s.flag.Name) }

func (s *Stepper) Render(isCursor, isEditing bool, maxWidth int) string {
	f := s.flag

	label := s.style.formatFlag(f)

	var valueDisplay string
	if isEditing {
		valueDisplay = fmt.Sprintf("[> %d +/- <]", s.value)
		if s.style.themed {
			valueDisplay = s.style.theme.Subheading.Render(valueDisplay)
		}
	} else {
		valueDisplay = fmt.Sprintf("[%d +/-]", s.value)
	}

	defVal, _ := strconv.Atoi(f.DefValue)
	return s.style.renderRow(isCursor, isEditing, f.Required, s.value != defVal, label, valueDisplay, maxWidth)
}
