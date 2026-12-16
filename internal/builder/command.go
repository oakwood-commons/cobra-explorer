package builder

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// StringArraySep separates individual elements of a stringArray flag value
// without conflicting with literal commas inside elements. NUL cannot appear
// in POSIX argv strings.
const StringArraySep = "\x00"

// maxRepeatedCountShorthand is the highest count flag value emitted as a

// repeated shorthand cluster (e.g. -vvvv). Higher counts use explicit
// assignment (-v=5) to stay compact.
const maxRepeatedCountShorthand = 4

// BuiltCommand holds the user's assembled command state.
type BuiltCommand struct {
	Node         *tree.CommandNode
	FlagValues   map[string]string
	Args         []string
	ArgSlotError error // non-nil when an empty positional slot precedes a filled slot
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

	// Positional args. Prepend "--" when any arg looks like a flag (starts
	// with "-" and is longer than a single "-") so pflag parses it as a
	// positional argument rather than a flag. Skip "--" when DisableFlagParsing
	// is set, because pflag would pass "--" through literally.
	if len(bc.Args) > 0 {
		if !bc.Node.DisableFlagParsing {
			for _, a := range bc.Args {
				if len(a) > 1 && a[0] == '-' {
					args = append(args, "--")
					break
				}
			}
		}
		args = append(args, bc.Args...)
	}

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
	case "stringSlice":
		var out []string
		for _, v := range strings.Split(val, ",") {
			v = strings.TrimSpace(v)
			if v != "" {
				out = append(out, flagArg, v)
			}
		}
		return out
	case "stringArray":
		// stringArray preserves literal commas inside each element; items are
		// separated by StringArraySep (\x00).
		var out []string
		for _, v := range strings.Split(val, StringArraySep) {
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

// UnsetRequiredFlags returns names of required flags (local or inherited,
// including hidden flags enforced by Cobra) that have no emitted value.
func (bc *BuiltCommand) UnsetRequiredFlags() []string {
	var missing []string
	seen := make(map[string]struct{})
	check := func(flags []tree.FlagInfo) {
		for _, f := range flags {
			if _, dup := seen[f.Name]; dup {
				continue
			}
			seen[f.Name] = struct{}{}
			if f.Required && !bc.isFlagSet(f) {
				missing = append(missing, f.Name)
			}
		}
	}
	check(bc.Node.Flags)
	check(bc.Node.InheritedFlags)
	return missing
}

// FlagGroupErrors validates Cobra 1.8+ flag-group constraints
// (RequiredTogether, OneRequired, MutuallyExclusive) and returns human-readable
// violation descriptions.
func (bc *BuiltCommand) FlagGroupErrors() []string {
	byName := make(map[string]tree.FlagInfo, len(bc.Node.Flags)+len(bc.Node.InheritedFlags))
	for _, f := range bc.Node.InheritedFlags {
		byName[f.Name] = f
	}
	for _, f := range bc.Node.Flags {
		byName[f.Name] = f
	}
	isSet := func(name string) bool {
		f, ok := byName[name]
		if !ok {
			return false
		}
		return bc.isFlagSet(f)
	}

	var errs []string
	for _, group := range bc.Node.RequiredTogether {
		var set, unset []string
		for _, name := range group {
			if isSet(name) {
				set = append(set, name)
			} else {
				unset = append(unset, name)
			}
		}
		if len(set) > 0 && len(unset) > 0 {
			errs = append(errs, fmt.Sprintf("required together [%s]: missing %s",
				strings.Join(group, ", "), strings.Join(unset, ", ")))
		}
	}
	for _, group := range bc.Node.OneRequired {
		anySet := false
		for _, name := range group {
			if isSet(name) {
				anySet = true
				break
			}
		}
		if !anySet {
			errs = append(errs, fmt.Sprintf("one required: %s", strings.Join(group, " | ")))
		}
	}
	for _, group := range bc.Node.MutuallyExclusive {
		var set []string
		for _, name := range group {
			if isSet(name) {
				set = append(set, name)
			}
		}
		if len(set) > 1 {
			errs = append(errs, fmt.Sprintf("mutually exclusive: %s", strings.Join(set, ", ")))
		}
	}
	return errs
}

func (bc *BuiltCommand) isFlagSet(f tree.FlagInfo) bool {
	val, ok := bc.FlagValues[f.Name]
	return ok && len(flagArgs(f, val)) > 0
}

// ArgsError validates positional arguments against slot-ordering rules,
// the command's Cobra ArgsValidator (when present), or the count of required
// <arg> placeholders parsed from cmd.Use.
func (bc *BuiltCommand) ArgsError() error {
	if bc.ArgSlotError != nil {
		return bc.ArgSlotError
	}
	if bc.Node.ArgsValidator != nil {
		return bc.Node.ArgsValidator(bc.Args)
	}
	required := 0
	for _, a := range bc.Node.Args {
		if a.Required {
			required++
		}
	}
	if required > 0 && len(bc.Args) < required {
		return fmt.Errorf("requires at least %d arg(s), received %d", required, len(bc.Args))
	}
	return nil
}

// IsValid returns true if all required flags, flag-group rules, and positional
// argument constraints are satisfied.
func (bc *BuiltCommand) IsValid() bool {
	return len(bc.UnsetRequiredFlags()) == 0 &&
		len(bc.FlagGroupErrors()) == 0 &&
		bc.ArgsError() == nil
}
