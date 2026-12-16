package flaginput

import (
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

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
	switch f.Type {
	case "bool":
		return NewToggle(f)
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
	case "count":
		return NewStepper(f)
	case "stringSlice", "stringArray":
		return NewSliceInput(f)
	default:
		if len(f.ValidValues) > 0 {
			return NewChoice(f)
		}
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
	lbl := argLabel(arg)
	switch {
	case arg.Variadic:
		fi.Type = "stringSlice"
		return &SliceInput{flag: fi, label: lbl}
	case len(arg.ValidValues) > 0:
		return &Choice{flag: fi, options: arg.ValidValues, selected: -1, label: lbl}
	default:
		return &TextInput{flag: fi, label: lbl}
	}
}

func flagLabel(f tree.FlagInfo) string {
	if f.Shorthand != "" {
		return fmt.Sprintf("-%s, --%-16s", f.Shorthand, f.Name)
	}
	return fmt.Sprintf("    --%-16s", f.Name)
}

func argLabel(arg tree.ArgInfo) string {
	tok := arg.Raw
	if tok == "" {
		name := arg.Name
		if arg.Variadic {
			name += "..."
		}
		if arg.Required {
			tok = "<" + name + ">"
		} else {
			tok = "[" + name + "]"
		}
	}
	return fmt.Sprintf("    %-18s", tok)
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
