package tree

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// ErrArgsValidatorPanicked is wrapped when a host CLI's cmd.Args callback
// panics during validation.
var ErrArgsValidatorPanicked = errors.New("cobra-explorer: args validator panicked")

// Cobra flag-group annotation keys (from github.com/spf13/cobra/flag_groups.go).
const (
	requiredAsGroupAnnotation   = "cobra_annotation_required_if_others_set"
	oneRequiredAnnotation       = "cobra_annotation_one_required"
	mutuallyExclusiveAnnotation = "cobra_annotation_mutually_exclusive"
)

// BuildOptions controls what is included during introspection.
type BuildOptions struct {
	ShowHidden           bool
	ShowDeprecated       bool
	BinaryName           string
	ExcludeCmd           *cobra.Command // Specific command pointer to exclude (preferred for self-exclusion)
	ExcludeNames         []string       // Command names to exclude at any depth (kept for direct BuildTree callers)
	ExcludeTopLevelNames []string       // Command names to exclude only as direct children of root
}

// BuildTree walks the cobra.Command hierarchy and produces an immutable
// CommandNode tree. This is called once at startup.
func BuildTree(root *cobra.Command, opts BuildOptions) *CommandNode {
	binaryName := opts.BinaryName
	if binaryName == "" {
		binaryName = root.Name()
	}
	return buildNode(root, nil, []string{binaryName}, 0, opts)
}

func buildNode(
	cmd *cobra.Command,
	parent *CommandNode,
	path []string,
	depth int,
	opts BuildOptions,
) *CommandNode {
	name := cmd.Name()
	if parent == nil && len(path) > 0 {
		name = path[0]
	}

	node := &CommandNode{
		Name:               name,
		FullPath:           append([]string{}, path...),
		Short:              cmd.Short,
		Long:               cmd.Long,
		Example:            cmd.Example,
		Aliases:            cmd.Aliases,
		Deprecated:         cmd.Deprecated,
		Hidden:             cmd.Hidden,
		Runnable:           cmd.Runnable(),
		DisableFlagParsing: cmd.DisableFlagParsing,
		GroupID:            cmd.GroupID,
		Annotations:        cmd.Annotations,
		Parent:             parent,
		Depth:              depth,
	}

	definedFlags := make(map[string]*pflag.Flag)

	// Extract local flags. Record every flag (including hidden ones) in
	// definedFlags so flag-group extraction matches Cobra's runtime
	// ValidateFlagGroups checks.
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		definedFlags[f.Name] = f
		if !opts.ShowHidden && f.Hidden {
			return
		}
		node.Flags = append(node.Flags, flagFromPflag(cmd, f, false))
	})

	// Extract inherited persistent flags
	cmd.InheritedFlags().VisitAll(func(f *pflag.Flag) {
		if _, exists := definedFlags[f.Name]; !exists {
			definedFlags[f.Name] = f
		}
		if !opts.ShowHidden && f.Hidden {
			return
		}
		node.InheritedFlags = append(node.InheritedFlags, flagFromPflag(cmd, f, true))
	})

	// Extract Cobra 1.8+ flag group relationships.
	node.RequiredTogether = extractFlagGroups(definedFlags, requiredAsGroupAnnotation)
	node.OneRequired = extractFlagGroups(definedFlags, oneRequiredAnnotation)
	node.MutuallyExclusive = extractFlagGroups(definedFlags, mutuallyExclusiveAnnotation)

	// Build usage line using FullPath (so BinaryName overrides are reflected)
	// plus any positional argument placeholders declared in cmd.Use.
	node.UseLine = buildUseLine(cmd, node)

	// Extract positional argument metadata and validator (read-only; never
	// invokes cmd.Args during tree construction).
	if cmd.Args != nil {
		node.ArgsValidator = wrapArgsValidator(cmd)
	}
	if !isSameFunc(cmd.Args, cobra.NoArgs) {
		validArgs := cleanValidArgs(cmd.ValidArgs)
		node.Args = parseUseArgs(cmd.Use, validArgs)
		if len(node.Args) == 0 && len(validArgs) > 0 {
			node.Args = []ArgInfo{{
				Name:        "arg",
				Raw:         "[arg]",
				ValidValues: validArgs,
			}}
		}
		if len(node.Args) == 0 && isSameFunc(cmd.Args, cobra.ArbitraryArgs) {
			node.AcceptsArbitraryArgs = true
		}
	}

	// Recurse into subcommands
	for _, child := range cmd.Commands() {
		if !opts.ShowHidden && child.Hidden {
			continue
		}
		if !opts.ShowDeprecated && child.Deprecated != "" {
			continue
		}
		if opts.ExcludeCmd != nil && child == opts.ExcludeCmd {
			continue
		}
		if isExcluded(child.Name(), opts.ExcludeNames) {
			continue
		}
		if depth == 0 && isExcluded(child.Name(), opts.ExcludeTopLevelNames) {
			continue
		}
		childPath := make([]string, len(path)+1)
		copy(childPath, path)
		childPath[len(path)] = child.Name()
		childNode := buildNode(child, node, childPath, depth+1, opts)
		node.Children = append(node.Children, childNode)
	}

	node.TotalLeaves = countLeaves(node)

	return node
}

func buildUseLine(cmd *cobra.Command, node *CommandNode) string {
	useLine := node.CommandString()
	if _, rest, ok := strings.Cut(strings.TrimSpace(cmd.Use), " "); ok {
		rest = strings.TrimSpace(rest)
		if rest != "" {
			useLine += " " + rest
		}
	}
	if !cmd.DisableFlagsInUseLine && len(node.AllFlags()) > 0 && !strings.Contains(useLine, "[flags]") {
		useLine += " [flags]"
	}
	return useLine
}

func flagFromPflag(cmd *cobra.Command, f *pflag.Flag, inherited bool) FlagInfo {
	fi := FlagInfo{
		Name:        f.Name,
		Shorthand:   f.Shorthand,
		Usage:       f.Usage,
		DefValue:    f.DefValue,
		Type:        f.Value.Type(),
		Required:    isRequired(f),
		Deprecated:  f.Deprecated,
		Hidden:      f.Hidden,
		Inherited:   inherited,
		NoOptDefVal: f.NoOptDefVal,
	}

	// Check for registered valid values via static completion annotations.
	if ann, ok := f.Annotations[cobra.BashCompCustom]; ok && len(ann) > 0 {
		fi.ValidValues = ann
	} else if fn, ok := cmd.GetFlagCompletionFunc(f.Name); ok && fn != nil {
		// Capture a panic-safe lazy wrapper for on-demand async suggestions;
		// never invoke during BuildTree so startup stays instant and pure.
		fi.CompletionFunc = wrapFlagCompletionFunc(cmd, fn)
	}

	return fi
}

// wrapFlagCompletionFunc wraps a Cobra flag completion callback for best-effort
// on-demand suggestions. It invokes fn with nil args and unparsed default flags
// (since Cobra flags are never mutated by the explorer), recovers panics, and
// ignores file/directory/error directives.
func wrapFlagCompletionFunc(cmd *cobra.Command, fn cobra.CompletionFunc) func(toComplete string) []string {
	return func(toComplete string) (values []string) {
		defer func() {
			if recover() != nil {
				values = nil
			}
		}()
		completions, directive := fn(cmd, nil, toComplete)
		const nonSuggestionDirectives = cobra.ShellCompDirectiveError |
			cobra.ShellCompDirectiveFilterFileExt |
			cobra.ShellCompDirectiveFilterDirs
		if directive&nonSuggestionDirectives != 0 || len(completions) == 0 {
			return nil
		}
		return cleanValidArgs(completions)
	}
}

// extractFlagGroups collects unique, sorted Cobra flag groups for the given
// annotation key, skipping groups that reference flags absent from definedFlags.
func extractFlagGroups(definedFlags map[string]*pflag.Flag, annotation string) [][]string {
	groupSet := make(map[string][]string)
	for _, f := range definedFlags {
		for _, rawGroup := range f.Annotations[annotation] {
			if _, seen := groupSet[rawGroup]; seen {
				continue
			}
			names := strings.Fields(rawGroup)
			if len(names) == 0 {
				continue
			}
			allDefined := true
			for _, n := range names {
				if _, exists := definedFlags[n]; !exists {
					allDefined = false
					break
				}
			}
			if !allDefined {
				continue
			}
			groupSet[rawGroup] = names
		}
	}
	if len(groupSet) == 0 {
		return nil
	}

	keys := make([]string, 0, len(groupSet))
	for k := range groupSet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	groups := make([][]string, 0, len(keys))
	for _, k := range keys {
		groups = append(groups, groupSet[k])
	}
	return groups
}

func isRequired(f *pflag.Flag) bool {
	ann, ok := f.Annotations[cobra.BashCompOneRequiredFlag]
	return ok && len(ann) > 0 && ann[0] == "true"
}

func countLeaves(node *CommandNode) int {
	if node.IsLeaf() {
		if node.Runnable {
			return 1
		}
		return 0
	}
	count := 0
	for _, child := range node.Children {
		count += child.TotalLeaves
	}
	if node.Runnable {
		count++
	}
	return count
}

func isExcluded(name string, excludes []string) bool {
	for _, ex := range excludes {
		if name == ex {
			return true
		}
	}
	return false
}

// wrapArgsValidator wraps cmd.Args in a panic-safe closure so a panicking
// custom validator in a host CLI cannot crash the TUI and returns an error
// instead of falsely marking invalid arguments as valid.
func wrapArgsValidator(cmd *cobra.Command) func(args []string) error {
	fn := cmd.Args
	return func(args []string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%w: %v", ErrArgsValidatorPanicked, r)
			}
		}()
		return fn(cmd, args)
	}
}

func isSameFunc(a, b cobra.PositionalArgs) bool {
	if a == nil || b == nil {
		return false
	}
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// cleanValidArgs strips optional tab-separated descriptions from Cobra's
// ValidArgs entries and deduplicates them while preserving order.
func cleanValidArgs(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		val, _, _ := strings.Cut(entry, "\t")
		if val == "" {
			continue
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		out = append(out, val)
	}
	return out
}

// parseUseArgs extracts positional argument placeholders from cmd.Use
// (everything after the command name), ignoring flag/option placeholders
// (such as [flags], [global flags], [options]) and "--".
func parseUseArgs(use string, validArgs []string) []ArgInfo {
	_, rest, ok := strings.Cut(strings.TrimSpace(use), " ")
	if !ok {
		return nil
	}

	var args []ArgInfo
	for _, tok := range splitUseTokens(rest) {
		if tok == "--" || tok == "[--]" || strings.HasPrefix(tok, "-") {
			continue
		}

		raw := tok
		variadic := false
		if strings.HasSuffix(tok, "...") {
			variadic = true
			tok = strings.TrimSuffix(tok, "...")
		}

		required := false
		name := tok
		switch {
		case strings.HasPrefix(tok, "<") && strings.HasSuffix(tok, ">") && len(tok) > 2:
			required = true
			name = tok[1 : len(tok)-1]
		case strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") && len(tok) > 2:
			name = tok[1 : len(tok)-1]
		}

		if strings.HasSuffix(name, "...") {
			variadic = true
			name = strings.TrimSuffix(name, "...")
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		lowerName := strings.ToLower(name)
		if lowerName == "flags" || lowerName == "options" ||
			strings.HasSuffix(lowerName, " flags") || strings.HasSuffix(lowerName, " options") {
			continue
		}

		info := ArgInfo{
			Name:     name,
			Raw:      raw,
			Required: required,
			Variadic: variadic,
		}
		// Cobra's ValidArgs describes the first positional argument; attach it
		// only to the first non-variadic slot so later slots remain free text.
		if len(args) == 0 && len(validArgs) > 0 && !variadic {
			info.ValidValues = validArgs
		}
		args = append(args, info)
	}
	return args
}

// splitUseTokens splits a cmd.Use argument spec into tokens while keeping
// multi-word bracketed placeholders like "[global flags]" intact.
func splitUseTokens(s string) []string {
	var tokens []string
	var cur strings.Builder
	bracketDepth := 0
	angleDepth := 0

	flush := func() {
		if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}

	for _, r := range s {
		switch r {
		case '[':
			bracketDepth++
			cur.WriteRune(r)
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
			}
			cur.WriteRune(r)
		case '<':
			angleDepth++
			cur.WriteRune(r)
		case '>':
			if angleDepth > 0 {
				angleDepth--
			}
			cur.WriteRune(r)
		case ' ', '\t':
			if bracketDepth == 0 && angleDepth == 0 {
				flush()
			} else {
				cur.WriteRune(r)
			}
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return tokens
}
