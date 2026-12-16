package flaginput_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oakwood-commons/cobra-explorer/internal/builder"
	"github.com/oakwood-commons/cobra-explorer/internal/flaginput"
	"github.com/oakwood-commons/cobra-explorer/internal/theme"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// key builds a tea.KeyPressMsg from a string for tests.
func key(s string) tea.KeyPressMsg {
	switch s {
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+a":
		return tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}
	case "ctrl+e":
		return tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	default:
		// Printable character: set Code and Text so both String() matching and
		// Text-based insertion behave like a real key press.
		r := []rune(s)
		return tea.KeyPressMsg{Code: r[0], Text: s}
	}
}

// typeString feeds each rune of s as a key into the input.
func typeString(fi flaginput.FlagInput, s string) flaginput.FlagInput {
	for _, r := range s {
		fi = fi.HandleKey(key(string(r)))
	}
	return fi
}

func TestNew_Dispatch(t *testing.T) {
	tests := []struct {
		name     string
		flagType string
		valid    []string
		// probe verifies the returned input behaves like the expected concrete type.
		probe func(t *testing.T, fi flaginput.FlagInput)
	}{
		{"bool→Toggle", "bool", nil, func(t *testing.T, fi flaginput.FlagInput) {
			// Toggle never enters focus.
			assert.False(t, fi.Focus().IsFocused())
			assert.Equal(t, "true", fi.HandleKey(key(" ")).Value())
		}},
		{"int→Text", "int", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Error(t, fi.SetValue("x").Validate())
		}},
		{"float→Text", "float64", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Error(t, fi.SetValue("x").Validate())
		}},
		{"duration→Text", "duration", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Error(t, fi.SetValue("x").Validate())
		}},
		{"count→Stepper", "count", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Equal(t, "1", fi.HandleKey(key("up")).Value())
		}},
		{"stringSlice→Slice", "stringSlice", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Equal(t, "a,b", fi.SetValue("a,b").Value())
		}},
		{"stringArray→Slice", "stringArray", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.Equal(t, "a,b", fi.SetValue("a,b").Value())
		}},
		{"string→Text", "string", nil, func(t *testing.T, fi flaginput.FlagInput) {
			assert.True(t, fi.Focus().IsFocused())
		}},
		{"enum→Choice", "string", []string{"a", "b"}, func(t *testing.T, fi flaginput.FlagInput) {
			// Choice selects first option on "down".
			assert.Equal(t, "a", fi.HandleKey(key("down")).Value())
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fi := flaginput.New(tree.FlagInfo{Name: "f", Type: tt.flagType, ValidValues: tt.valid})
			require.NotNil(t, fi)
			tt.probe(t, fi)
		})
	}
}

func TestValidateInt(t *testing.T) {
	assert.NoError(t, flaginput.ValidateInt(""))
	assert.NoError(t, flaginput.ValidateInt("42"))
	assert.NoError(t, flaginput.ValidateInt("-7"))
	assert.Error(t, flaginput.ValidateInt("abc"))
	assert.Error(t, flaginput.ValidateInt("3.14"))
}

func TestValidateUint(t *testing.T) {
	assert.NoError(t, flaginput.ValidateUint(""))
	assert.NoError(t, flaginput.ValidateUint("0"))
	assert.NoError(t, flaginput.ValidateUint("42"))
	assert.Error(t, flaginput.ValidateUint("-1"))
	assert.Error(t, flaginput.ValidateUint("abc"))
}

func TestNew_NumericBitSizeValidation(t *testing.T) {
	tests := []struct {
		flagType string
		valid    []string
		invalid  []string
	}{
		{"int", []string{"-42", "0", "42"}, []string{"99999999999999999999999", "abc"}},
		{"int8", []string{"-128", "0", "127"}, []string{"-129", "128", "abc"}},
		{"int16", []string{"-32768", "32767"}, []string{"-32769", "32768"}},
		{"int32", []string{"-2147483648", "2147483647"}, []string{"2147483648"}},
		{"int64", []string{"-9223372036854775808", "9223372036854775807"}, []string{"9223372036854775808"}},
		{"uint", []string{"0", "42"}, []string{"-1", "99999999999999999999999"}},
		{"uint8", []string{"0", "255"}, []string{"-1", "256"}},
		{"uint16", []string{"0", "65535"}, []string{"-1", "65536"}},
		{"uint32", []string{"0", "4294967295"}, []string{"-1", "4294967296"}},
		{"uint64", []string{"0", "18446744073709551615"}, []string{"-1", "18446744073709551616"}},
		{"float32", []string{"-3.5", "3.4e38"}, []string{"1e40", "abc"}},
		{"float64", []string{"-3.5", "1e100"}, []string{"abc"}},
	}
	for _, tt := range tests {
		t.Run(tt.flagType, func(t *testing.T) {
			fi := flaginput.New(tree.FlagInfo{Name: "n", Type: tt.flagType})
			for _, v := range tt.valid {
				assert.NoErrorf(t, fi.SetValue(v).Validate(), "%s should accept %q", tt.flagType, v)
			}
			for _, v := range tt.invalid {
				assert.Errorf(t, fi.SetValue(v).Validate(), "%s should reject %q", tt.flagType, v)
			}
		})
	}
}

func TestTextInput_ValidateChecksBufferWhileFocused(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "port", Type: "uint16"}).Focus()
	fi = typeString(fi, "abc")
	assert.Error(t, fi.Validate(), "Validate should inspect the live editing buffer while focused")

	fi = fi.HandleKey(key("ctrl+u"))
	fi = typeString(fi, "8080")
	assert.NoError(t, fi.Validate())
}

func TestValidateFloat(t *testing.T) {
	assert.NoError(t, flaginput.ValidateFloat(""))
	assert.NoError(t, flaginput.ValidateFloat("3.14"))
	assert.NoError(t, flaginput.ValidateFloat("-2"))
	assert.Error(t, flaginput.ValidateFloat("abc"))
}

func TestValidateDuration(t *testing.T) {
	assert.NoError(t, flaginput.ValidateDuration(""))
	assert.NoError(t, flaginput.ValidateDuration("30s"))
	assert.NoError(t, flaginput.ValidateDuration("5m"))
	assert.Error(t, flaginput.ValidateDuration("later"))
}

// --- TextInput ---

func TestTextInput_TypeAndBlur(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "name", Type: "string"})
	assert.Equal(t, "", fi.Value())
	assert.False(t, fi.IsFocused())

	fi = fi.Focus()
	assert.True(t, fi.IsFocused())
	fi = typeString(fi, "prod")
	// Value only commits on Blur.
	assert.Equal(t, "", fi.Value())

	fi = fi.Blur()
	assert.False(t, fi.IsFocused())
	assert.Equal(t, "prod", fi.Value())
}

func TestTextInput_Editing(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "name", Type: "string"}).Focus()
	fi = typeString(fi, "helo")
	// Move left once, insert 'l' to make "hello".
	fi = fi.HandleKey(key("left"))
	fi = fi.HandleKey(key("l"))
	fi = fi.Blur()
	assert.Equal(t, "hello", fi.Value())
}

func TestTextInput_Backspace(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "string"}).Focus()
	fi = typeString(fi, "abc")
	fi = fi.HandleKey(key("backspace"))
	fi = fi.Blur()
	assert.Equal(t, "ab", fi.Value())
}

func TestTextInput_Delete(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "string"}).Focus()
	fi = typeString(fi, "abc")
	fi = fi.HandleKey(key("home"))
	fi = fi.HandleKey(key("delete"))
	fi = fi.Blur()
	assert.Equal(t, "bc", fi.Value())
}

func TestTextInput_HomeEnd(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "string"}).Focus()
	fi = typeString(fi, "xyz")
	fi = fi.HandleKey(key("home"))
	fi = fi.HandleKey(key("A")) // insert at start
	fi = fi.HandleKey(key("end"))
	fi = fi.HandleKey(key("Z")) // insert at end
	fi = fi.Blur()
	assert.Equal(t, "AxyzZ", fi.Value())
}

func TestTextInput_CtrlU_Clears(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "string"}).Focus()
	fi = typeString(fi, "clearme")
	fi = fi.HandleKey(key("ctrl+u"))
	fi = fi.Blur()
	assert.Equal(t, "", fi.Value())
}

func TestTextInput_SetValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "string"})
	fi = fi.SetValue("preset")
	assert.Equal(t, "preset", fi.Value())
}

func TestTextInput_Validate(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "n", Type: "int"})
	fi = fi.SetValue("abc")
	assert.Error(t, fi.Validate())
	fi = fi.SetValue("5")
	assert.NoError(t, fi.Validate())
}

func TestTextInput_Render(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "name", Shorthand: "n", Type: "string"})
	fi = fi.SetValue("prod")
	out := fi.Render(true, false, 80)
	assert.Contains(t, out, "name")
	assert.Contains(t, out, "prod")
	assert.Contains(t, out, ">")
}

// --- Toggle ---

func TestToggle_ToggleValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "verbose", Type: "bool"})
	assert.Equal(t, "", fi.Value())

	fi = fi.HandleKey(key(" "))
	assert.Equal(t, "true", fi.Value())

	fi = fi.HandleKey(key("enter"))
	assert.Equal(t, "", fi.Value())
}

func TestToggle_DefaultTrue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "bool", DefValue: "true"})
	assert.Equal(t, "true", fi.Value())
	assert.Contains(t, fi.Render(false, false, 80), "[x]")

	// Toggling off emits explicit "false" so the builder can emit --flag=false.
	fi = fi.HandleKey(key(" "))
	assert.Equal(t, "false", fi.Value())
	assert.Contains(t, fi.Render(false, false, 80), "[ ]")

	// Toggling back on restores "true".
	fi = fi.HandleKey(key("enter"))
	assert.Equal(t, "true", fi.Value())

	// SetValue("false") unchecks; SetValue("") resets to default ("true").
	fi = fi.SetValue("false")
	assert.Equal(t, "false", fi.Value())
	fi = fi.SetValue("")
	assert.Equal(t, "true", fi.Value())
}

func TestToggle_SetValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "bool"})
	fi = fi.SetValue("true")
	assert.Equal(t, "true", fi.Value())
	fi = fi.SetValue("")
	assert.Equal(t, "", fi.Value())
}

func TestToggle_NeverFocused(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "bool"})
	assert.False(t, fi.IsFocused())
	assert.False(t, fi.Focus().IsFocused())
	assert.NoError(t, fi.Validate())
}

func TestToggle_Render(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "verbose", Type: "bool"})
	assert.Contains(t, fi.Render(false, false, 80), "[ ]")
	fi = fi.SetValue("true")
	assert.Contains(t, fi.Render(false, false, 80), "[x]")
}

// --- Choice ---

func TestChoice_Navigation(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "level", Type: "string", ValidValues: []string{"low", "mid", "high"}})
	assert.Equal(t, "", fi.Value())

	// Down from unselected selects first.
	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "low", fi.Value())

	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "mid", fi.Value())

	fi = fi.HandleKey(key("up"))
	assert.Equal(t, "low", fi.Value())

	// Can't go above first.
	fi = fi.HandleKey(key("up"))
	assert.Equal(t, "low", fi.Value())
}

func TestChoice_ClampsAtEnd(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "l", Type: "string", ValidValues: []string{"a", "b"}})
	fi = fi.HandleKey(key("down"))
	fi = fi.HandleKey(key("down"))
	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "b", fi.Value())
}

func TestChoice_SetValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "l", Type: "string", ValidValues: []string{"a", "b", "c"}})
	fi = fi.SetValue("c")
	assert.Equal(t, "c", fi.Value())
	// Unknown value resets to none.
	fi = fi.SetValue("zzz")
	assert.Equal(t, "", fi.Value())
}

func TestChoice_FocusBlur(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "l", Type: "string", ValidValues: []string{"a"}})
	assert.False(t, fi.IsFocused())
	fi = fi.Focus()
	assert.True(t, fi.IsFocused())
	fi = fi.Blur()
	assert.False(t, fi.IsFocused())
	assert.NoError(t, fi.Validate())
}

// --- Slice ---

func TestSlice_AddValues(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"}).Focus()
	fi = typeString(fi, "a")
	fi = fi.HandleKey(key(",")) // commit "a"
	fi = typeString(fi, "b")
	fi = fi.Blur() // commits "b"
	assert.Equal(t, "a,b", fi.Value())
}

func TestSlice_BackspaceRemovesLastValueWhenBufferEmpty(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	fi = fi.SetValue("a,b,c")
	fi = fi.Focus() // buffer empty
	fi = fi.HandleKey(key("backspace"))
	fi = fi.Blur()
	assert.Equal(t, "a,b", fi.Value())
}

func TestSlice_SetValueEmptyClears(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	fi = fi.SetValue("x,y")
	assert.Equal(t, "x,y", fi.Value())
	fi = fi.SetValue("")
	assert.Equal(t, "", fi.Value())
}

func TestSlice_Render(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	fi = fi.SetValue("a,b")
	out := fi.Render(false, false, 80)
	assert.Contains(t, out, "a, b")
	assert.NoError(t, fi.Validate())
}

// --- Stepper ---

func TestStepper_IncrementDecrement(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "count"})
	assert.Equal(t, "", fi.Value()) // 0 renders as empty

	fi = fi.HandleKey(key("up"))
	assert.Equal(t, "1", fi.Value())
	fi = fi.HandleKey(key("up"))
	assert.Equal(t, "2", fi.Value())
	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "1", fi.Value())
}

func TestStepper_DoesNotGoNegative(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "count"})
	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "", fi.Value()) // stays at 0
}

func TestStepper_DefaultValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "count", DefValue: "3"})
	assert.Equal(t, "3", fi.Value())
}

func TestStepper_SetValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "v", Type: "count"})
	fi = fi.SetValue("5")
	assert.Equal(t, "5", fi.Value())
	assert.NoError(t, fi.Validate())
	assert.False(t, fi.IsFocused())
}

func TestStepper_Render(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "verbosity", Type: "count"})
	fi = fi.SetValue("2")
	out := fi.Render(true, false, 80)
	assert.Contains(t, out, "2")
	assert.Contains(t, out, "+/-")
}

// --- Accessors & shared rendering behavior ---

func TestFlag_AccessorReturnsMetadata(t *testing.T) {
	types := []struct {
		flagType string
		valid    []string
	}{
		{"string", nil},
		{"bool", nil},
		{"count", nil},
		{"stringSlice", nil},
		{"string", []string{"a", "b"}},
	}
	for _, tt := range types {
		t.Run(tt.flagType, func(t *testing.T) {
			fi := flaginput.New(tree.FlagInfo{Name: "myflag", Type: tt.flagType, ValidValues: tt.valid})
			assert.Equal(t, "myflag", fi.Flag().Name)
			assert.Equal(t, tt.flagType, fi.Flag().Type)
		})
	}
}

func TestRender_NoShorthand(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "config", Type: "string"})
	out := fi.Render(false, false, 80)
	assert.Contains(t, out, "--config")
	assert.NotContains(t, out, "-, ")
}

func TestRender_TruncatesToMaxWidth(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "averylongflagname", Shorthand: "a", Type: "string"})
	fi = fi.SetValue("some-long-value-here")
	out := fi.Render(true, false, 20)
	assert.LessOrEqual(t, len(out), 20)
	assert.Contains(t, out, "...")
}

func TestTextRender_ShowsDefaultValue(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "region", Type: "string", DefValue: "us-east"})
	out := fi.Render(false, false, 80)
	assert.Contains(t, out, "us-east")
}

func TestTextRender_EditingShortBuffer(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "name", Type: "string"}).Focus()
	fi = typeString(fi, "hi")
	out := fi.Render(true, true, 80)
	assert.Contains(t, out, "hi")
	assert.LessOrEqual(t, lipgloss.Width(out), 80)
}

func TestTextRender_EditingLongBufferScrolls(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "name", Type: "string"}).Focus()
	fi = typeString(fi, "abcdefghijklmnopqrstuvwxyz0123456789")
	// A width that shows the edit buffer but is narrow enough to force
	// horizontal scrolling to keep the tail and cursor visible.
	out := fi.Render(true, true, 60)
	assert.Contains(t, out, "0123456789", "scrolled view should keep the cursor tail visible")
	assert.LessOrEqual(t, lipgloss.Width(out), 60)
}

func TestTextInput_MultiByteUTF8AndEmoji(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "msg", Type: "string"}).Focus()
	fi = typeString(fi, "café日本語🚀")
	fi = fi.HandleKey(key("left"))
	fi = fi.HandleKey(key("X"))
	fi = fi.HandleKey(key("backspace"))
	out := fi.Render(true, true, 40)
	assert.True(t, utf8.ValidString(out), "rendered output must remain valid UTF-8")
	assert.LessOrEqual(t, lipgloss.Width(out), 40)
	fi = fi.Blur()
	assert.Equal(t, "café日本語🚀", fi.Value())
}

func TestTextInput_SuggestionsAcceptAndCycle(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "env", Type: "string"})
	sug, ok := fi.(flaginput.Suggester)
	require.True(t, ok, "TextInput should implement Suggester")
	sug.SetSuggestions([]string{"production", "preview", "staging"})

	fi = fi.Focus()
	fi = typeString(fi, "pr")
	// Down cycles to next matching suggestion ("preview"), Right at end accepts it.
	fi = fi.HandleKey(key("down"))
	fi = fi.HandleKey(key("right"))
	fi = fi.Blur()
	assert.Equal(t, "preview", fi.Value())

	// Right in the middle of text moves cursor instead of accepting suggestion.
	fi = fi.SetValue("").Focus()
	fi = typeString(fi, "pr")
	fi = fi.HandleKey(key("left"))
	fi = fi.HandleKey(key("right"))
	// Narrow width with active ghost suggestion stays within maxWidth.
	out := fi.Render(true, true, 36)
	assert.LessOrEqual(t, lipgloss.Width(out), 36)
	fi = fi.Blur()
	assert.Equal(t, "pr", fi.Value())
}

func TestTextInput_HandlePaste(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "msg", Type: "string"}).Focus()
	ph, ok := fi.(flaginput.PasteHandler)
	require.True(t, ok)
	fi = ph.HandlePaste(tea.PasteMsg{Content: "pasted-value"})
	fi = fi.Blur()
	assert.Equal(t, "pasted-value", fi.Value())
}

func TestNew_TypedFlagWithValidValuesGetsChoice(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "level", Type: "int", ValidValues: []string{"1", "2", "3"}})
	fi = fi.HandleKey(key("down"))
	assert.Equal(t, "1", fi.Value())
}

func TestNew_SliceAndCountKeepDedicatedWidgetsDespiteValidValues(t *testing.T) {
	sliceFI := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice", ValidValues: []string{"a", "b"}}).Focus()
	sliceFI = typeString(sliceFI, "x")
	sliceFI = sliceFI.HandleKey(key(","))
	sliceFI = typeString(sliceFI, "y")
	sliceFI = sliceFI.Blur()
	assert.Equal(t, "x,y", sliceFI.Value(), "stringSlice must keep SliceInput multi-value editing")

	countFI := flaginput.New(tree.FlagInfo{Name: "verbose", Type: "count", ValidValues: []string{"1", "2"}})
	countFI = countFI.HandleKey(key("+"))
	assert.Equal(t, "1", countFI.Value(), "count must keep Stepper widget")
}

func TestChoice_ClearSelection(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "level", Type: "string", ValidValues: []string{"low", "high"}})
	fi = fi.HandleKey(key("down"))
	require.Equal(t, "low", fi.Value())

	fi = fi.HandleKey(key("backspace"))
	assert.Equal(t, "", fi.Value())
}

func TestChoiceRender_EditingShowsCaret(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "level", Type: "string", ValidValues: []string{"low", "high"}})
	fi = fi.SetValue("low")
	out := fi.Render(true, true, 80)
	assert.Contains(t, out, "low")
	assert.Contains(t, out, "v]") // dropdown caret in editing mode
}

func TestChoiceRender_DefaultAndEmpty(t *testing.T) {
	withDef := flaginput.New(tree.FlagInfo{Name: "l", Type: "string", ValidValues: []string{"a"}, DefValue: "a"})
	assert.Contains(t, withDef.Render(false, false, 80), "a")

	empty := flaginput.New(tree.FlagInfo{Name: "l", Type: "string", ValidValues: []string{"a"}})
	assert.Contains(t, empty.Render(false, false, 80), "[")
}

func TestSlice_StringArrayPreservesCommasAndDefaultShown(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "header", Type: "stringArray", DefValue: "[default]"})
	// Default value is rendered when unset.
	assert.Contains(t, fi.Render(false, false, 80), "[default]")

	fi = fi.Focus()
	fi = typeString(fi, "a,b")
	fi = fi.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	fi = typeString(fi, "c,d")
	fi = fi.HandleKey(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	fi = typeString(fi, "e,f")
	fi = fi.Blur()
	assert.Equal(t, "a,b"+builder.StringArraySep+"c,d"+builder.StringArraySep+"e,f", fi.Value())
	// Rendered stringArray separates items with " | " so internal commas stay visually distinct.
	assert.Contains(t, fi.Render(false, false, 80), "[a,b | c,d | e,f]")
}

func TestSliceRender_EditingKeepsActiveBufferVisible(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"}).Focus()
	for _, item := range []string{"alpha-one", "beta-two", "gamma-three", "delta-four"} {
		fi = typeString(fi, item)
		fi = fi.HandleKey(key(","))
	}
	fi = typeString(fi, "tail")
	out := fi.Render(true, true, 50)
	assert.Contains(t, out, "tail", "active editing buffer must remain visible on the right")
	assert.Contains(t, out, "<", "overflowed earlier items should show left-clip marker")
	assert.LessOrEqual(t, lipgloss.Width(out), 50)
}

func TestStepper_EditingIndicator(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "verbose", Type: "count"})
	assert.False(t, fi.IsFocused())
	fi = fi.Focus()
	assert.True(t, fi.IsFocused())
	assert.Contains(t, fi.Render(true, true, 80), "[> 0 +/- <]")
	fi = fi.Blur()
	assert.False(t, fi.IsFocused())
}

func TestSliceRender_EditingShowsBuffer(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"}).Focus()
	fi = typeString(fi, "a")
	fi = fi.HandleKey(key(",")) // commit "a"
	fi = typeString(fi, "bee")  // pending buffer
	out := fi.Render(true, true, 80)
	assert.Contains(t, out, "a")
	assert.Contains(t, out, "bee")
	assert.LessOrEqual(t, lipgloss.Width(out), 80)
	assert.True(t, strings.Contains(out, "[a, "))
}

func TestSliceRender_Empty(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	out := fi.Render(false, false, 80)
	assert.Contains(t, out, "[")
}

func TestSlice_CursorMovement(t *testing.T) {
	fi := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"}).Focus()
	fi = typeString(fi, "abc")
	fi = fi.HandleKey(key("left"))
	fi = fi.HandleKey(key("left"))
	fi = fi.HandleKey(key("right"))
	// Insert marker in the middle: buffer "abc", cursor at index 2.
	fi = typeString(fi, "X")
	fi = fi.Blur()
	assert.Equal(t, "abXc", fi.Value())
}

func TestNewArg_DispatchAndRender(t *testing.T) {
	t.Run("text positional arg renders without double dash", func(t *testing.T) {
		fi := flaginput.NewArg(tree.ArgInfo{Name: "key", Raw: "[key]"})
		fi = fi.Focus()
		fi = typeString(fi, "theme")
		fi = fi.Blur()
		assert.Equal(t, "theme", fi.Value())
		out := fi.Render(true, false, 80)
		assert.Contains(t, out, "[key]")
		assert.NotContains(t, out, "--key")
		assert.Contains(t, out, "[theme]")
	})

	t.Run("valid values positional arg dispatches to Choice", func(t *testing.T) {
		fi := flaginput.NewArg(tree.ArgInfo{Name: "shell", Raw: "<shell>", Required: true, ValidValues: []string{"bash", "zsh"}})
		fi = fi.HandleKey(key("down"))
		assert.Equal(t, "bash", fi.Value())
		assert.Contains(t, fi.Render(false, false, 80), "<shell>")
	})

	t.Run("variadic positional arg dispatches to SliceInput", func(t *testing.T) {
		fi := flaginput.NewArg(tree.ArgInfo{Name: "files", Raw: "<files...>", Required: true, Variadic: true}).Focus()
		fi = typeString(fi, "a.go")
		fi = fi.HandleKey(key(","))
		fi = typeString(fi, "b.go")
		fi = fi.Blur()
		assert.Equal(t, "a.go,b.go", fi.Value())
		assert.Contains(t, fi.Render(false, false, 80), "<files...>")
	})
}

func TestComputeLabelWidthAndApplyStyle(t *testing.T) {
	shortFlag := flaginput.New(tree.FlagInfo{Name: "port", Shorthand: "p", Type: "int", DefValue: "8080"})
	longFlag := flaginput.New(tree.FlagInfo{Name: "max-concurrent-requests", Type: "int", Required: true})
	veryLongFlag := flaginput.New(tree.FlagInfo{Name: "this-flag-name-exceeds-twenty-eight-characters", Type: "string"})
	longVarArg := flaginput.NewArg(tree.ArgInfo{Name: "source-directory", Required: true, Variadic: true})

	assert.Equal(t, 16, flaginput.ComputeLabelWidth([]flaginput.FlagInput{shortFlag}))
	assert.Equal(t, 23, flaginput.ComputeLabelWidth([]flaginput.FlagInput{shortFlag, longFlag}))
	assert.Equal(t, 28, flaginput.ComputeLabelWidth([]flaginput.FlagInput{veryLongFlag}))
	// "<source-directory...>" is 21 chars wide -> width needed is 21-2 = 19 (> 16).
	assert.Equal(t, 19, flaginput.ComputeLabelWidth([]flaginput.FlagInput{longVarArg}))

	// Apply light theme across arg + shorthand flag + required flag and verify
	// exact column alignment for "[" and exact "*" placement after the label.
	group := []flaginput.FlagInput{longVarArg, shortFlag, longFlag}
	labelW := flaginput.ComputeLabelWidth(group)
	flaginput.ApplyStyle(theme.Light(), labelW, group)

	argPlain := ansi.Strip(longVarArg.Render(false, false, 80))
	shortPlain := ansi.Strip(shortFlag.Render(false, false, 80))
	reqPlain := ansi.Strip(longFlag.Render(true, false, 80))

	assert.Equal(t, strings.Index(shortPlain, "["), strings.Index(argPlain, "["),
		"variadic arg and shorthand flag must align at the same value column")
	assert.Equal(t, strings.Index(shortPlain, "["), strings.Index(reqPlain, "["),
		"required flag and optional flag must align at the same value column")
	assert.Contains(t, reqPlain, "--max-concurrent-requests* [",
		"required marker '*' must appear immediately after the padded label")
	assert.Contains(t, shortPlain, "8080")

	// Narrow-width themed editing for TextInput and SliceInput stays within maxWidth.
	longFlag = longFlag.Focus()
	longFlag = typeString(longFlag, "42")
	assert.LessOrEqual(t, lipgloss.Width(longFlag.Render(true, true, 30)), 30)

	sliceFI := flaginput.New(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	flaginput.ApplyStyle(theme.Light(), 16, []flaginput.FlagInput{sliceFI})
	sliceFI = sliceFI.Focus()
	sliceFI = typeString(sliceFI, "alpha")
	sliceFI = sliceFI.HandleKey(key(","))
	sliceFI = typeString(sliceFI, "beta")
	assert.LessOrEqual(t, lipgloss.Width(sliceFI.Render(true, true, 30)), 30)

	// Per-widget themed render checks: Toggle (DefValue true vs false), Choice, Stepper (non-zero default).
	togDefTrue := flaginput.New(tree.FlagInfo{Name: "color", Type: "bool", DefValue: "true"})
	choiceFI := flaginput.New(tree.FlagInfo{Name: "env", Type: "string", ValidValues: []string{"dev", "prod"}, DefValue: "dev"})
	stepDefNonZero := flaginput.New(tree.FlagInfo{Name: "verbosity", Type: "count", DefValue: "2"})
	widgets := []flaginput.FlagInput{togDefTrue, choiceFI, stepDefNonZero}
	flaginput.ApplyStyle(theme.Default(), 16, widgets)

	// Toggle with DefValue="true": unchanged renders dim, toggled off renders highlighted (differs from default styling).
	togUnchanged := togDefTrue.Render(false, false, 80)
	togDefTrue = togDefTrue.SetValue("false")
	togOverridden := togDefTrue.Render(false, false, 80)
	assert.NotEqual(t, togUnchanged, togOverridden)
	assert.Contains(t, ansi.Strip(togOverridden), "[ ]")

	// Choice: default vs explicitly selected vs editing.
	choiceDefault := choiceFI.Render(false, false, 80)
	choiceFI = choiceFI.SetValue("prod")
	choiceSelected := choiceFI.Render(false, false, 80)
	assert.NotEqual(t, choiceDefault, choiceSelected)
	assert.Contains(t, ansi.Strip(choiceFI.Render(true, true, 80)), "[prod v]")

	// Stepper with non-zero default: unchanged at DefValue="2" vs incremented to 3.
	stepUnchanged := stepDefNonZero.Render(false, false, 80)
	stepDefNonZero = stepDefNonZero.HandleKey(key("+"))
	stepOverridden := stepDefNonZero.Render(false, false, 80)
	assert.NotEqual(t, stepUnchanged, stepOverridden)
	assert.Contains(t, ansi.Strip(stepOverridden), "[3 +/-]")

	// Transparent "terminal" theme keeps no opaque background escapes on surface cells.
	termTheme, ok := theme.Get("terminal")
	require.True(t, ok)
	termFlag := flaginput.New(tree.FlagInfo{Name: "host", Type: "string", DefValue: "localhost"})
	flaginput.ApplyStyle(termTheme, 16, []flaginput.FlagInput{termFlag})
	assert.NotContains(t, termFlag.Render(false, false, 80), "48;")
}
