package flaginput

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/oakwood-commons/cobra-explorer/internal/builder"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// SliceInput handles stringSlice (comma-delimited) and stringArray
// (comma-preserving, multi-element) flags.
type SliceInput struct {
	flag      tree.FlagInfo
	arg       *tree.ArgInfo // non-nil when rendering a positional argument slot
	style     rowStyle
	arrayMode bool // true for pflag stringArray (preserves literal commas in items)
	values    []string
	input     textinput.Model
	focused   bool
}

// NewSliceInput creates a multi-value flag input.
func NewSliceInput(f tree.FlagInfo) FlagInput {
	return newSliceInput(f)
}

func newSliceInput(f tree.FlagInfo) *SliceInput {
	return &SliceInput{
		flag:      f,
		arrayMode: f.Type == "stringArray",
		input:     newEmbeddedTextInput(),
	}
}

func (s *SliceInput) sep() string {
	if s.arrayMode {
		return builder.StringArraySep
	}
	return ","
}

func (s *SliceInput) displaySep() string {
	if s.arrayMode {
		return " | "
	}
	return ", "
}

func (s *SliceInput) Flag() tree.FlagInfo { return s.flag }
func (s *SliceInput) IsFocused() bool     { return s.focused }

func (s *SliceInput) Value() string {
	if len(s.values) == 0 {
		return ""
	}
	return strings.Join(s.values, s.sep())
}

func (s *SliceInput) SetValue(v string) FlagInput {
	if v == "" {
		s.values = nil
	} else {
		s.values = strings.Split(v, s.sep())
	}
	return s
}

func (s *SliceInput) Focus() FlagInput {
	s.focused = true
	s.input.SetValue("")
	s.input.CursorEnd()
	_ = s.input.Focus()
	return s
}

func (s *SliceInput) Blur() FlagInput {
	s.commitBuffer()
	s.input.Blur()
	s.focused = false
	return s
}

func (s *SliceInput) commitBuffer() {
	raw := s.input.Value()
	if !s.arrayMode {
		raw = strings.TrimSpace(raw)
	}
	if raw != "" {
		s.values = append(s.values, raw)
	}
	s.input.SetValue("")
	s.input.CursorEnd()
}

func (s *SliceInput) HandleKey(msg tea.KeyPressMsg) FlagInput {
	switch msg.String() {
	case "backspace":
		if s.input.Value() == "" && len(s.values) > 0 {
			s.values = s.values[:len(s.values)-1]
			return s
		}
	case ",":
		if !s.arrayMode {
			s.commitBuffer()
			return s
		}
	case "alt+enter", "ctrl+n":
		if s.arrayMode {
			s.commitBuffer()
			return s
		}
	}
	s.input, _ = s.input.Update(msg)
	return s
}

// HandlePaste forwards bracketed paste messages to the embedded text input.
func (s *SliceInput) HandlePaste(msg tea.PasteMsg) FlagInput {
	s.input, _ = s.input.Update(msg)
	return s
}

func (s *SliceInput) Validate() error { return nil }

func (s *SliceInput) applyRowStyle(rs rowStyle) {
	s.style = rs
	if rs.themed {
		s.input.SetStyles(textInputStylesFromTheme(rs.theme))
	}
}

func (s *SliceInput) labelWidthNeeded() int {
	return argLabelWidthNeeded(s.arg, s.flag.Name)
}

func (s *SliceInput) Render(isCursor, isEditing bool, maxWidth int) string {
	f := s.flag

	var label string
	if s.arg != nil {
		label = s.style.formatArg(*s.arg)
	} else {
		label = s.style.formatFlag(f)
	}

	var valueDisplay string
	valueIsSet := false
	switch {
	case isEditing:
		valueDisplay = s.renderEditValue(label, maxWidth)
	case len(s.values) > 0:
		valueDisplay = "[" + strings.Join(s.values, s.displaySep()) + "]"
		valueIsSet = true
	case cleanSliceDefValue(f.DefValue) != "":
		valueDisplay = "[" + cleanSliceDefValue(f.DefValue) + "]"
	default:
		valueDisplay = "[        ]"
	}

	return s.style.renderRow(isCursor, isEditing, f.Required, valueIsSet, label, valueDisplay, maxWidth)
}

// renderEditValue renders committed items alongside the live edit buffer,
// left-clipping older committed items with "<" so the active cursor always
// remains visible inside maxWidth.
func (s *SliceInput) renderEditValue(label string, maxWidth int) string {
	existing := strings.Join(s.values, s.displaySep())
	if existing != "" {
		existing += s.displaySep()
	}

	ti := s.input
	if maxWidth <= 0 {
		if s.style.themed {
			return s.style.theme.Subheading.Render("[") + s.style.theme.Heading.Render(existing) + ti.View() + s.style.theme.Subheading.Render("]")
		}
		return "[" + existing + ti.View() + "]"
	}

	// Space available inside "[" and "]": total - cursor(2) - label - reqMark(1) - space(1) - brackets(2).
	innerAvail := maxWidth - lipgloss.Width(label) - 6
	if innerAvail < 2 {
		innerAvail = 2
	}

	// Reserve at least half the box (or enough for the live input) for the
	// active buffer so typing stays comfortable even with many prior items.
	minBufCols := innerAvail / 2
	if minBufCols < 2 {
		minBufCols = 2
	}
	maxExistingCols := innerAvail - minBufCols
	existingW := lipgloss.Width(existing)
	if existingW > maxExistingCols {
		if maxExistingCols <= 1 {
			existing = "<"
		} else {
			keep := maxExistingCols - 1
			existing = "<" + ansi.Cut(existing, existingW-keep, existingW)
		}
		existingW = lipgloss.Width(existing)
	}

	// bubbles textinput renders Width+1 columns (including trailing cursor).
	tiWidth := innerAvail - existingW - 1
	if tiWidth < 1 {
		tiWidth = 1
	}
	ti.SetWidth(tiWidth)
	ti.SetCursor(ti.Position())

	if s.style.themed {
		return s.style.theme.Subheading.Render("[") + s.style.theme.Heading.Render(existing) + ti.View() + s.style.theme.Subheading.Render("]")
	}
	return "[" + existing + ti.View() + "]"
}

// cleanSliceDefValue strips pflag's surrounding "[...]" brackets from default
// slice values (e.g. "[default]" -> "default") and returns "" for empty slices.
func cleanSliceDefValue(def string) string {
	def = strings.TrimSpace(def)
	if def == "" || def == "[]" {
		return ""
	}
	if strings.HasPrefix(def, "[") && strings.HasSuffix(def, "]") {
		def = strings.TrimSpace(def[1 : len(def)-1])
	}
	return def
}
