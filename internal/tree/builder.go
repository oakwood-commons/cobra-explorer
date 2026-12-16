package tree

import (
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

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
		Name:        name,
		FullPath:    append([]string{}, path...),
		Short:       cmd.Short,
		Long:        cmd.Long,
		Example:     cmd.Example,
		Aliases:     cmd.Aliases,
		Deprecated:  cmd.Deprecated,
		Hidden:      cmd.Hidden,
		Runnable:    cmd.Runnable(),
		GroupID:     cmd.GroupID,
		Annotations: cmd.Annotations,
		Parent:      parent,
		Depth:       depth,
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
		node.Flags = append(node.Flags, flagFromPflag(f, false))
	})

	// Extract inherited persistent flags
	cmd.InheritedFlags().VisitAll(func(f *pflag.Flag) {
		if _, exists := definedFlags[f.Name]; !exists {
			definedFlags[f.Name] = f
		}
		if !opts.ShowHidden && f.Hidden {
			return
		}
		node.InheritedFlags = append(node.InheritedFlags, flagFromPflag(f, true))
	})

	// Extract Cobra 1.8+ flag group relationships.
	node.RequiredTogether = extractFlagGroups(definedFlags, requiredAsGroupAnnotation)
	node.OneRequired = extractFlagGroups(definedFlags, oneRequiredAnnotation)
	node.MutuallyExclusive = extractFlagGroups(definedFlags, mutuallyExclusiveAnnotation)

	// Build usage line using FullPath (so BinaryName overrides are reflected)
	// plus any positional argument placeholders declared in cmd.Use.
	node.UseLine = buildUseLine(cmd, node)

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

func flagFromPflag(f *pflag.Flag, inherited bool) FlagInfo {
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
	}

	return fi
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
