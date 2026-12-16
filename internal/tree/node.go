package tree

import "strings"

// CommandNode is the internal model of a command, decoupled from cobra.Command.
// Immutable after construction.
type CommandNode struct {
	// Identity
	Name     string
	FullPath []string // e.g., ["mycli", "run", "solution"]

	// Documentation
	Short      string
	Long       string
	UseLine    string // Full usage line including positional placeholders (respects BinaryName)
	Example    string
	Aliases    []string
	Deprecated string

	// Metadata
	Hidden             bool
	Runnable           bool // true if the command has Run or RunE set
	DisableFlagParsing bool
	GroupID            string

	// Flags (local to this command)
	Flags []FlagInfo

	// Persistent flags inherited from ancestors
	InheritedFlags []FlagInfo

	// Flag relationship metadata (Cobra 1.8+)
	RequiredTogether  [][]string
	OneRequired       [][]string
	MutuallyExclusive [][]string

	// Positional argument metadata
	Args                 []ArgInfo
	ArgsValidator        func(args []string) error
	AcceptsArbitraryArgs bool

	// Hierarchy
	Children []*CommandNode
	Parent   *CommandNode

	// Annotations from cobra (pass-through)
	Annotations map[string]string

	// Computed fields
	Depth       int
	TotalLeaves int
}

// ArgInfo describes a positional argument slot parsed from cmd.Use or ValidArgs.
type ArgInfo struct {
	Name        string   // Display name without surrounding brackets (e.g. "key", "files")
	Raw         string   // Original token from cmd.Use (e.g. "[key]", "<files...>")
	Required    bool     // True when declared as required (e.g. <arg>)
	Variadic    bool     // True when declared variadic (e.g. <files...>, [args...])
	ValidValues []string // Static allowed values from cmd.ValidArgs
}

// FlagInfo is a snapshot of a pflag.Flag, decoupled from the live flag set.
type FlagInfo struct {
	Name        string
	Shorthand   string
	Usage       string
	DefValue    string
	Type        string // pflag type name: "string", "bool", "int", "stringSlice", etc.
	Required    bool
	Deprecated  string
	Hidden      bool
	Inherited   bool
	NoOptDefVal string

	// Enum support: if the flag has registered static completion values.
	ValidValues []string

	// Dynamic completion callback captured lazily from Cobra's
	// RegisterFlagCompletionFunc. Never invoked during BuildTree; called
	// asynchronously on demand when the user edits the flag.
	CompletionFunc func(toComplete string) []string
}

// IsLeaf returns true if the node has no visible children.
func (n *CommandNode) IsLeaf() bool {
	return len(n.Children) == 0
}

// CommandString returns the full command path as a string.
func (n *CommandNode) CommandString() string {
	return strings.Join(n.FullPath, " ")
}

// AllFlags returns local flags + inherited flags in display order:
// required first, then local, then inherited.
func (n *CommandNode) AllFlags() []FlagInfo {
	var required, local []FlagInfo
	inherited := make([]FlagInfo, 0, len(n.InheritedFlags))
	for _, f := range n.Flags {
		if f.Hidden {
			continue
		}
		if f.Required {
			required = append(required, f)
		} else {
			local = append(local, f)
		}
	}
	for _, f := range n.InheritedFlags {
		if f.Hidden {
			continue
		}
		if f.Required {
			required = append(required, f)
		} else {
			inherited = append(inherited, f)
		}
	}
	result := make([]FlagInfo, 0, len(required)+len(local)+len(inherited))
	result = append(result, required...)
	result = append(result, local...)
	result = append(result, inherited...)
	return result
}
