package flaginput

import (
	"fmt"
	"strconv"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/oakwood-commons/cobra-explorer/internal/theme"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

const (
	defaultLabelWidth = 16
	maxLabelWidth     = 28
)

// rowStyle holds optional visual configuration applied to a FlagInput.
// Its zero value renders plain unstyled text with defaultLabelWidth (16).
type rowStyle struct {
	theme      theme.Theme
	themed     bool
	labelWidth int
}

func (rs rowStyle) width() int {
	if rs.labelWidth > 0 {
		return rs.labelWidth
	}
	return defaultLabelWidth
}

func (rs rowStyle) formatFlag(f tree.FlagInfo) string {
	w := rs.width()
	if f.Shorthand != "" {
		return fmt.Sprintf("-%s, --%-*s", f.Shorthand, w, f.Name)
	}
	return fmt.Sprintf("    --%-*s", w, f.Name)
}

func argToken(arg tree.ArgInfo) string {
	if arg.Raw != "" {
		return arg.Raw
	}
	name := arg.Name
	if arg.Variadic {
		name += "..."
	}
	if arg.Required {
		return "<" + name + ">"
	}
	return "[" + name + "]"
}

func (rs rowStyle) formatArg(arg tree.ArgInfo) string {
	// Align with formatFlag ("    --" + w cols -> "    " + (w+2) cols).
	return fmt.Sprintf("    %-*s", rs.width()+2, argToken(arg))
}

func (rs rowStyle) renderRow(isCursor, isEditing, required, valueIsSet bool, label, valueDisplay string, maxWidth int) string {
	prefix := "  "
	if isCursor {
		prefix = "> "
	}
	reqMark := " "
	if required {
		reqMark = "*"
	}
	sep := " "
	if rs.themed {
		if isCursor {
			prefix = rs.theme.Subheading.Render(prefix)
			label = rs.theme.Heading.Render(label)
		} else {
			prefix = rs.theme.Body.Render(prefix)
			label = rs.theme.Body.Render(label)
		}
		if required {
			reqMark = rs.theme.Warning.Render("*")
		} else {
			reqMark = rs.theme.Whitespace.Render(" ")
		}
		sep = rs.theme.Whitespace.Render(" ")
		if !isEditing {
			if valueIsSet {
				valueDisplay = rs.theme.Heading.Render(valueDisplay)
			} else {
				valueDisplay = rs.theme.Dim.Render(valueDisplay)
			}
		}
	}
	line := prefix + label + reqMark + sep + valueDisplay
	return truncateLine(line, maxWidth)
}

func textInputStylesFromTheme(th theme.Theme) textinput.Styles {
	st := textinput.StyleState{
		Text:        th.Body,
		Placeholder: th.Dim,
		Suggestion:  th.Dim,
		Prompt:      th.Body,
	}
	return textinput.Styles{
		Focused: st,
		Blurred: st,
		Cursor: textinput.CursorStyle{
			Color: th.Subheading.GetForeground(),
			Shape: tea.CursorBlock,
			Blink: false,
		},
	}
}

type styleable interface {
	applyRowStyle(rs rowStyle)
	labelWidthNeeded() int
}

// ComputeLabelWidth returns a dynamic flag/argument column width derived from
// the longest rendered label in groups, clamped to [defaultLabelWidth, maxLabelWidth].
func ComputeLabelWidth(groups ...[]FlagInput) int {
	w := defaultLabelWidth
	for _, group := range groups {
		for _, fi := range group {
			var n int
			if s, ok := fi.(styleable); ok {
				n = s.labelWidthNeeded()
			} else {
				n = lipgloss.Width(fi.Flag().Name)
			}
			if n > w {
				w = n
			}
		}
	}
	if w > maxLabelWidth {
		w = maxLabelWidth
	}
	return w
}

func argLabelWidthNeeded(arg *tree.ArgInfo, flagName string) int {
	if arg == nil {
		return lipgloss.Width(flagName)
	}
	// formatArg gives width()+2 columns to argToken because it omits "--".
	n := lipgloss.Width(argToken(*arg)) - 2
	if n < 0 {
		return 0
	}
	return n
}

// ApplyStyle applies a theme and aligned label width to every FlagInput in groups.
func ApplyStyle(th theme.Theme, labelWidth int, groups ...[]FlagInput) {
	rs := rowStyle{
		theme:      th,
		themed:     true,
		labelWidth: labelWidth,
	}
	for _, group := range groups {
		for _, fi := range group {
			if s, ok := fi.(styleable); ok {
				s.applyRowStyle(rs)
			}
		}
	}
}

// Suggester is optionally implemented by inputs that support inline
// autocomplete suggestions (such as TextInput).
type Suggester interface {
	SetSuggestions(suggestions []string)
}

// PasteHandler is optionally implemented by inputs that accept bracketed paste.
type PasteHandler interface {
	HandlePaste(msg tea.PasteMsg) FlagInput
}

// FlagInput is the interface for type-aware flag value editing.
type FlagInput interface {
	// Flag returns the flag metadata.
	Flag() tree.FlagInfo

	// Value returns the current string value (empty = not set).
	Value() string

	// SetValue sets the value programmatically.
	SetValue(v string) FlagInput

	// Focus activates inline editing.
	Focus() FlagInput

	// Blur deactivates editing.
	Blur() FlagInput

	// IsFocused returns whether this input is actively being edited.
	IsFocused() bool

	// HandleKey processes a keypress while editing.
	HandleKey(msg tea.KeyPressMsg) FlagInput

	// Render produces the display line for this flag.
	Render(isCursor, isEditing bool, maxWidth int) string

	// Validate checks if the current value is valid for the flag type.
	Validate() error
}

// Validator is a function that validates a flag value string.
type Validator func(value string) error

// New creates the appropriate FlagInput for the given flag type.
func New(f tree.FlagInfo) FlagInput {
	// Keep multi-value, toggle, and count flags on their dedicated widgets even
	// if ValidValues is present so they don't lose multi-value or stepper input.
	switch f.Type {
	case "bool":
		return NewToggle(f)
	case "count":
		return NewStepper(f)
	case "stringSlice", "stringArray":
		return NewSliceInput(f)
	}
	if len(f.ValidValues) > 0 {
		return NewChoice(f)
	}
	switch f.Type {
	case "int":
		return NewTextInput(f, ValidateIntBitSize(strconv.IntSize))
	case "int8":
		return NewTextInput(f, ValidateIntBitSize(8))
	case "int16":
		return NewTextInput(f, ValidateIntBitSize(16))
	case "int32":
		return NewTextInput(f, ValidateIntBitSize(32))
	case "int64":
		return NewTextInput(f, ValidateIntBitSize(64))
	case "uint":
		return NewTextInput(f, ValidateUintBitSize(strconv.IntSize))
	case "uint8":
		return NewTextInput(f, ValidateUintBitSize(8))
	case "uint16":
		return NewTextInput(f, ValidateUintBitSize(16))
	case "uint32":
		return NewTextInput(f, ValidateUintBitSize(32))
	case "uint64":
		return NewTextInput(f, ValidateUintBitSize(64))
	case "float32":
		return NewTextInput(f, ValidateFloatBitSize(32))
	case "float64":
		return NewTextInput(f, ValidateFloatBitSize(64))
	case "duration":
		return NewTextInput(f, ValidateDuration)
	default:
		return NewTextInput(f, nil)
	}
}

// NewArg creates an input widget for a positional argument slot.
func NewArg(arg tree.ArgInfo) FlagInput {
	fi := tree.FlagInfo{
		Name:        arg.Name,
		Type:        "string",
		Required:    arg.Required,
		ValidValues: arg.ValidValues,
	}
	argCopy := arg
	switch {
	case arg.Variadic:
		fi.Type = "stringSlice"
		s := newSliceInput(fi)
		s.arg = &argCopy
		return s
	case len(arg.ValidValues) > 0:
		return &Choice{flag: fi, options: arg.ValidValues, selected: -1, arg: &argCopy}
	default:
		t := newTextInput(fi, nil)
		t.arg = &argCopy
		return t
	}
}

// truncateLine truncates s to at most maxWidth display cells without splitting
// multi-byte UTF-8 runes, wide East-Asian/emoji graphemes, or ANSI sequences.
func truncateLine(s string, maxWidth int) string {
	if maxWidth <= 0 || lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth <= 3 {
		return ansi.Truncate(s, maxWidth, "")
	}
	return ansi.Truncate(s, maxWidth, "...")
}

// ValidateInt checks if a string is a valid signed 64-bit integer.
func ValidateInt(v string) error {
	return ValidateIntBitSize(64)(v)
}

// ValidateIntBitSize returns a validator for signed integers of the given bit width.
func ValidateIntBitSize(bitSize int) Validator {
	return func(v string) error {
		if v == "" {
			return nil
		}
		if _, err := strconv.ParseInt(v, 10, bitSize); err != nil {
			return fmt.Errorf("expected int%d, got %q", bitSize, v)
		}
		return nil
	}
}

// ValidateUint checks if a string is a valid unsigned 64-bit integer.
func ValidateUint(v string) error {
	return ValidateUintBitSize(64)(v)
}

// ValidateUintBitSize returns a validator for unsigned integers of the given bit width.
func ValidateUintBitSize(bitSize int) Validator {
	return func(v string) error {
		if v == "" {
			return nil
		}
		if _, err := strconv.ParseUint(v, 10, bitSize); err != nil {
			return fmt.Errorf("expected uint%d, got %q", bitSize, v)
		}
		return nil
	}
}

// ValidateFloat checks if a string is a valid 64-bit floating-point number.
func ValidateFloat(v string) error {
	return ValidateFloatBitSize(64)(v)
}

// ValidateFloatBitSize returns a validator for floating-point numbers of the given bit width.
func ValidateFloatBitSize(bitSize int) Validator {
	return func(v string) error {
		if v == "" {
			return nil
		}
		if _, err := strconv.ParseFloat(v, bitSize); err != nil {
			return fmt.Errorf("expected float%d, got %q", bitSize, v)
		}
		return nil
	}
}

// ValidateDuration checks if a string is a valid Go duration.
func ValidateDuration(v string) error {
	if v == "" {
		return nil
	}
	_, err := time.ParseDuration(v)
	if err != nil {
		return fmt.Errorf("expected duration (e.g., 30s, 5m), got %q", v)
	}
	return nil
}
