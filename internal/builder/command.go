package builder

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// maxRepeatedCountShorthand is the highest count flag value emitted as a
// repeated shorthand cluster (e.g. -vvvv). Higher counts use explicit
// assignment (-v=5) to stay compact.
const maxRepeatedCountShorthand = 4

// BuiltCommand holds the user's assembled command state.
type BuiltCommand struct {
	Node       *tree.CommandNode
	FlagValues map[string]string
	Args       []string
}

// NewBuiltCommand creates a BuiltCommand for the given node with no values set.
func NewBuiltCommand(node *tree.CommandNode) *BuiltCommand {
	return &BuiltCommand{
		Node:       node,
		FlagValues: make(map[string]string),
	}
}

// SetFlag sets a flag value, including an explicit empty string ("").
// Use UnsetFlag to clear a flag so it is omitted from the built command.
func (bc *BuiltCommand) SetFlag(name, value string) {
	bc.FlagValues[name] = value
}

// UnsetFlag removes a flag so it is omitted from the built command.
func (bc *BuiltCommand) UnsetFlag(name string) {
	delete(bc.FlagValues, name)
}

// ToArgs produces the argument slice for cobra (without the binary name).
func (bc *BuiltCommand) ToArgs() []string {
	var args []string

	// Command path (skip binary name which is index 0)
	if len(bc.Node.FullPath) > 1 {
		args = append(args, bc.Node.FullPath[1:]...)
	}

	// Flags in deterministic order (follow AllFlags order)
	allFlags := bc.Node.AllFlags()
	for _, f := range allFlags {
		val, ok := bc.FlagValues[f.Name]
		if !ok {
			continue
		}
		args = append(args, flagArgs(f, val)...)
	}

	// Positional args
	args = append(args, bc.Args...)

	return args
}

// flagArgs formats a single set flag into CLI argument tokens, or returns nil
// when the value matches the flag's implicit default and should be omitted.
func flagArgs(f tree.FlagInfo, val string) []string {
	// Prefer the shorthand form when the flag defines one.
	flagArg := "--" + f.Name
	if f.Shorthand != "" {
		flagArg = "-" + f.Shorthand
	}

	switch f.Type {
	case "bool":
		if f.DefValue == "true" {
			if val == "false" {
				return []string{flagArg + "=false"}
			}
			return nil
		}
		if val == "true" {
			return []string{flagArg}
		}
		return nil
	case "count":
		n, err := strconv.Atoi(val)
		if err != nil || n <= 0 {
			return nil
		}
		switch {
		case f.Shorthand != "" && n <= maxRepeatedCountShorthand:
			return []string{"-" + strings.Repeat(f.Shorthand, n)}
		case n == 1:
			return []string{flagArg}
		default:
			return []string{fmt.Sprintf("%s=%d", flagArg, n)}
		}
	case "stringSlice", "stringArray":
		var out []string
		for _, v := range strings.Split(val, ",") {
			v = strings.TrimSpace(v)
			if v != "" {
				out = append(out, flagArg, v)
			}
		}
		return out
	default:
		if f.NoOptDefVal != "" {
			// pflag does not consume a separate argv token for flags with
			// NoOptDefVal; use "=" syntax. For an empty value, use the long
			// form because pflag only recognizes "-f=val" when val is
			// non-empty (len(shorthands) > 2).
			if val == "" {
				return []string{"--" + f.Name + "="}
			}
			return []string{flagArg + "=" + val}
		}
		return []string{flagArg, val}
	}
}

// String renders the full command as a copy-pasteable POSIX shell string.
func (bc *BuiltCommand) String() string {
	args := bc.ToArgs()
	parts := make([]string, 0, 1+len(args))
	if len(bc.Node.FullPath) > 0 {
		parts = append(parts, bc.Node.FullPath[0])
	}
	parts = append(parts, args...)

	quoted := make([]string, 0, len(parts))
	for _, p := range parts {
		quoted = append(quoted, shellQuote(p))
	}
	return strings.Join(quoted, " ")
}

// shellQuote returns s safe to interpolate as a single POSIX shell word.
// Strings composed solely of shell-safe characters are returned unchanged;
// everything else (including empty strings) is wrapped in single quotes, with
// each embedded single quote closed, backslash-escaped, and reopened.
func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if isShellSafe(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isShellSafe(s string) bool {
	// Empty strings need quotes; leading "=" triggers zsh command-path
	// expansion (=ls -> /bin/ls).
	if s == "" || s[0] == '=' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '_', '@', '%', '+', '=', ':', ',', '.', '/', '-':
			continue
		default:
			return false
		}
	}
	return true
}

// UnsetRequiredFlags returns names of required flags that have no emitted value.
func (bc *BuiltCommand) UnsetRequiredFlags() []string {
	var missing []string
	for _, f := range bc.Node.Flags {
		if f.Required {
			val, ok := bc.FlagValues[f.Name]
			if !ok || len(flagArgs(f, val)) == 0 {
				missing = append(missing, f.Name)
			}
		}
	}
	return missing
}

// IsValid returns true if all required flags are set.
func (bc *BuiltCommand) IsValid() bool {
	return len(bc.UnsetRequiredFlags()) == 0
}
