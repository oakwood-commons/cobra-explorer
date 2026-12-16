package tree_test

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

func TestCommandNode_IsLeaf(t *testing.T) {
	leaf := &tree.CommandNode{Name: "leaf"}
	assert.True(t, leaf.IsLeaf())

	parent := &tree.CommandNode{
		Name:     "parent",
		Children: []*tree.CommandNode{leaf},
	}
	assert.False(t, parent.IsLeaf())
}

func TestCommandNode_AllFlags_Ordering(t *testing.T) {
	node := &tree.CommandNode{
		Name: "deploy",
		Flags: []tree.FlagInfo{
			{Name: "optional", Type: "string"},
			{Name: "required", Type: "string", Required: true},
			{Name: "hidden", Type: "string", Hidden: true},
		},
		InheritedFlags: []tree.FlagInfo{
			{Name: "inherited", Type: "string", Inherited: true},
			{Name: "hiddenInherited", Type: "string", Hidden: true},
		},
	}

	all := node.AllFlags()
	names := make([]string, len(all))
	for i, f := range all {
		names[i] = f.Name
	}

	// Order: required, then local (non-required), then inherited.
	// Hidden flags are excluded.
	assert.Equal(t, []string{"required", "optional", "inherited"}, names)
}

func TestCommandNode_AllFlags_Empty(t *testing.T) {
	node := &tree.CommandNode{Name: "x"}
	assert.Empty(t, node.AllFlags())
}

func TestBuildTree_ShowHidden(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	visible := &cobra.Command{Use: "visible"}
	hidden := &cobra.Command{Use: "hidden", Hidden: true}
	root.AddCommand(visible, hidden)

	// Default: hidden excluded.
	def := tree.BuildTree(root, tree.BuildOptions{})
	assert.Len(t, def.Children, 1)

	// ShowHidden: hidden included.
	shown := tree.BuildTree(root, tree.BuildOptions{ShowHidden: true})
	assert.Len(t, shown.Children, 2)
}

func TestBuildTree_ShowDeprecated(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	normal := &cobra.Command{Use: "normal"}
	deprecated := &cobra.Command{Use: "old", Deprecated: "use normal"}
	root.AddCommand(normal, deprecated)

	def := tree.BuildTree(root, tree.BuildOptions{})
	assert.Len(t, def.Children, 1)

	shown := tree.BuildTree(root, tree.BuildOptions{ShowDeprecated: true})
	assert.Len(t, shown.Children, 2)
}

func TestBuildTree_ExcludeNames(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	keep := &cobra.Command{Use: "keep"}
	drop := &cobra.Command{Use: "explore"}
	root.AddCommand(keep, drop)

	node := tree.BuildTree(root, tree.BuildOptions{ExcludeNames: []string{"explore"}})
	require.Len(t, node.Children, 1)
	assert.Equal(t, "keep", node.Children[0].Name)
}

func TestBuildTree_BinaryNameOverride(t *testing.T) {
	root := &cobra.Command{Use: "actualname"}
	root.AddCommand(&cobra.Command{Use: "sub"})

	node := tree.BuildTree(root, tree.BuildOptions{BinaryName: "mycli"})
	assert.Equal(t, "mycli", node.Name)
	assert.Equal(t, []string{"mycli"}, node.FullPath)
	require.Len(t, node.Children, 1)
	assert.Equal(t, "sub", node.Children[0].Name)
	assert.Equal(t, []string{"mycli", "sub"}, node.Children[0].FullPath)
}

func TestBuildTree_InheritedFlags(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	root.PersistentFlags().String("config", "", "config file")
	sub := &cobra.Command{Use: "sub", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	root.AddCommand(sub)

	node := tree.BuildTree(root, tree.BuildOptions{})
	require.Len(t, node.Children, 1)
	subNode := node.Children[0]

	var found bool
	for _, f := range subNode.InheritedFlags {
		if f.Name == "config" {
			found = true
			assert.True(t, f.Inherited)
		}
	}
	assert.True(t, found, "sub should inherit the persistent 'config' flag")
}

func TestBuildTree_TotalLeaves(t *testing.T) {
	root := &cobra.Command{Use: "root"}
	group := &cobra.Command{Use: "group"}
	leaf1 := &cobra.Command{Use: "l1", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	leaf2 := &cobra.Command{Use: "l2", RunE: func(_ *cobra.Command, _ []string) error { return nil }}
	group.AddCommand(leaf1, leaf2)
	root.AddCommand(group)

	node := tree.BuildTree(root, tree.BuildOptions{})
	assert.Equal(t, 2, node.TotalLeaves)
}

func TestCommandNode_AllFlags_RequiredInheritedSortedFirst(t *testing.T) {
	node := &tree.CommandNode{
		Name: "deploy",
		Flags: []tree.FlagInfo{
			{Name: "local-opt", Type: "string"},
			{Name: "local-req", Type: "string", Required: true},
		},
		InheritedFlags: []tree.FlagInfo{
			{Name: "global-opt", Type: "string", Inherited: true},
			{Name: "global-req", Type: "string", Inherited: true, Required: true},
		},
	}

	all := node.AllFlags()
	names := make([]string, len(all))
	for i, f := range all {
		names[i] = f.Name
	}
	assert.Equal(t, []string{"local-req", "global-req", "local-opt", "global-opt"}, names)
}

func TestBuildTree_ExcludeCmd(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	explorerCmd := &cobra.Command{Use: "tui", Short: "Renamed explorer"}
	dataCmd := &cobra.Command{Use: "data", Short: "Data operations"}
	nestedExplore := &cobra.Command{Use: "explore", Short: "Explore datasets"}
	dataCmd.AddCommand(nestedExplore)
	root.AddCommand(explorerCmd, dataCmd)

	node := tree.BuildTree(root, tree.BuildOptions{ExcludeCmd: explorerCmd})
	require.Len(t, node.Children, 1)
	assert.Equal(t, "data", node.Children[0].Name)
	require.Len(t, node.Children[0].Children, 1)
	assert.Equal(t, "explore", node.Children[0].Children[0].Name)
}

func TestBuildTree_ExcludeTopLevelNames(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	topExplore := &cobra.Command{Use: "explore"}
	dataCmd := &cobra.Command{Use: "data"}
	nestedExplore := &cobra.Command{Use: "explore"}
	dataCmd.AddCommand(nestedExplore)
	root.AddCommand(topExplore, dataCmd)

	node := tree.BuildTree(root, tree.BuildOptions{ExcludeTopLevelNames: []string{"explore"}})
	require.Len(t, node.Children, 1)
	assert.Equal(t, "data", node.Children[0].Name)
	require.Len(t, node.Children[0].Children, 1)
	assert.Equal(t, "explore", node.Children[0].Children[0].Name)
}

func TestBuildTree_MarkPersistentFlagRequired(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().String("token", "", "auth token")
	require.NoError(t, root.MarkPersistentFlagRequired("token"))

	deploy := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().String("region", "", "target region")
	root.AddCommand(deploy)

	node := tree.BuildTree(root, tree.BuildOptions{})
	require.Len(t, node.Children, 1)
	all := node.Children[0].AllFlags()
	require.Len(t, all, 2)
	assert.Equal(t, "token", all[0].Name, "required inherited flag must sort before optional local flags")
	assert.True(t, all[0].Required)
	assert.True(t, all[0].Inherited)
}

func TestBuildTree_FlagGroups(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().String("token", "", "auth token")
	cmd := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	cmd.Flags().String("user", "", "username")
	cmd.Flags().String("pass", "", "password")
	cmd.Flags().Bool("json", false, "json output")
	cmd.Flags().Bool("yaml", false, "yaml output")
	cmd.Flags().String("file", "", "manifest file")
	cmd.Flags().String("url", "", "manifest url")
	cmd.Flags().Bool("legacy", false, "hidden flag in group")
	require.NoError(t, cmd.Flags().MarkHidden("legacy"))
	cmd.MarkFlagsRequiredTogether("user", "pass")
	cmd.MarkFlagsMutuallyExclusive("json", "yaml")
	cmd.MarkFlagsMutuallyExclusive("json", "legacy")
	cmd.MarkFlagsOneRequired("file", "url")
	root.AddCommand(cmd)

	node := tree.BuildTree(root, tree.BuildOptions{})
	require.Len(t, node.Children, 1)
	deploy := node.Children[0]

	assert.Equal(t, [][]string{{"user", "pass"}}, deploy.RequiredTogether)
	assert.Equal(t, [][]string{{"json", "legacy"}, {"json", "yaml"}}, deploy.MutuallyExclusive)
	assert.Equal(t, [][]string{{"file", "url"}}, deploy.OneRequired)
}

func TestBuildTree_UseLine(t *testing.T) {
	root := &cobra.Command{Use: "demo"}
	setCmd := &cobra.Command{
		Use:  "set [key] [value]",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	setCmd.Flags().Bool("global", false, "global config")

	plainCmd := &cobra.Command{
		Use:  "version",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	root.AddCommand(setCmd, plainCmd)

	node := tree.BuildTree(root, tree.BuildOptions{BinaryName: "mycli"})
	byName := make(map[string]*tree.CommandNode)
	for _, ch := range node.Children {
		byName[ch.Name] = ch
	}

	assert.Equal(t, "mycli set [key] [value] [flags]", byName["set"].UseLine)
	assert.Equal(t, "mycli version", byName["version"].UseLine)
}
