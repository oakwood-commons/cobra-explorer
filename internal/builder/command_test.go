package builder_test

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oakwood-commons/cobra-explorer/internal/builder"
	"github.com/oakwood-commons/cobra-explorer/internal/tree"
)

// leafNode builds a runnable node with the given flags for testing.
func leafNode(flags ...tree.FlagInfo) *tree.CommandNode {
	return &tree.CommandNode{
		Name:     "deploy",
		FullPath: []string{"mycli", "run", "deploy"},
		Runnable: true,
		Flags:    flags,
	}
}

func TestNewBuiltCommand(t *testing.T) {
	node := leafNode()
	bc := builder.NewBuiltCommand(node)

	require.NotNil(t, bc)
	assert.Equal(t, node, bc.Node)
	assert.NotNil(t, bc.FlagValues)
	assert.Empty(t, bc.FlagValues)
	assert.Empty(t, bc.Args)
}

func TestBuiltCommand_SetFlagAndUnsetFlag(t *testing.T) {
	bc := builder.NewBuiltCommand(leafNode(tree.FlagInfo{Name: "name", Type: "string"}))

	bc.SetFlag("name", "prod")
	assert.Equal(t, "prod", bc.FlagValues["name"])

	// Overwrite.
	bc.SetFlag("name", "staging")
	assert.Equal(t, "staging", bc.FlagValues["name"])

	// Explicit empty string is preserved so callers can pass --name ''.
	bc.SetFlag("name", "")
	val, ok := bc.FlagValues["name"]
	assert.True(t, ok)
	assert.Equal(t, "", val)
	assert.Equal(t, []string{"run", "deploy", "--name", ""}, bc.ToArgs())
	assert.Equal(t, "mycli run deploy --name ''", bc.String())

	// UnsetFlag clears the flag so it is omitted.
	bc.UnsetFlag("name")
	_, ok = bc.FlagValues["name"]
	assert.False(t, ok)
	assert.Equal(t, []string{"run", "deploy"}, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_Path(t *testing.T) {
	bc := builder.NewBuiltCommand(leafNode())
	// Binary name (index 0) is stripped, sub-path kept.
	assert.Equal(t, []string{"run", "deploy"}, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_SingleElementPath(t *testing.T) {
	node := &tree.CommandNode{Name: "mycli", FullPath: []string{"mycli"}, Runnable: true}
	bc := builder.NewBuiltCommand(node)
	assert.Empty(t, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_FlagTypes(t *testing.T) {
	node := leafNode(
		tree.FlagInfo{Name: "name", Type: "string"},
		tree.FlagInfo{Name: "verbose", Type: "bool"},
		tree.FlagInfo{Name: "count", Type: "int"},
		tree.FlagInfo{Name: "tags", Type: "stringSlice"},
	)
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("name", "prod")
	bc.SetFlag("verbose", "true")
	bc.SetFlag("count", "3")
	bc.SetFlag("tags", "a, b ,c")

	args := bc.ToArgs()
	assert.Equal(t, []string{
		"run", "deploy",
		"--name", "prod",
		"--verbose",
		"--count", "3",
		"--tags", "a",
		"--tags", "b",
		"--tags", "c",
	}, args)
}

func TestBuiltCommand_ToArgs_BoolFalseOmitted(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "verbose", Type: "bool"})
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("verbose", "false")
	assert.Equal(t, []string{"run", "deploy"}, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_PrefersShorthand(t *testing.T) {
	node := leafNode(
		tree.FlagInfo{Name: "name", Shorthand: "n", Type: "string"},
		tree.FlagInfo{Name: "verbose", Shorthand: "v", Type: "bool"},
		tree.FlagInfo{Name: "tags", Shorthand: "t", Type: "stringSlice"},
		tree.FlagInfo{Name: "region", Type: "string"}, // no shorthand
	)
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("name", "prod")
	bc.SetFlag("verbose", "true")
	bc.SetFlag("tags", "a,b")
	bc.SetFlag("region", "us-east")

	assert.Equal(t, []string{
		"run", "deploy",
		"-n", "prod",
		"-v",
		"-t", "a",
		"-t", "b",
		"--region", "us-east",
	}, bc.ToArgs())

	assert.Equal(t, "mycli run deploy -n prod -v -t a -t b --region us-east", bc.String())
}

func TestBuiltCommand_ToArgs_EmptyFlagSkipped(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "name", Type: "string"})
	bc := builder.NewBuiltCommand(node)
	// Never set — should be skipped.
	assert.Equal(t, []string{"run", "deploy"}, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_SliceSkipsEmptyElements(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "tags", Type: "stringSlice"})
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("tags", "a,,  ,b")
	assert.Equal(t, []string{"run", "deploy", "--tags", "a", "--tags", "b"}, bc.ToArgs())
}

func TestBuiltCommand_ToArgs_StringArrayPreservesCommas(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	cmd := &cobra.Command{
		Use:  "req",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	cmd.Flags().StringArrayP("header", "H", nil, "HTTP headers")
	root.AddCommand(cmd)

	node := tree.BuildTree(root, tree.BuildOptions{}).Children[0]
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("header", "Accept: text/html, application/json"+builder.StringArraySep+"X-Tag: a,b")

	args := bc.ToArgs()
	assert.Equal(t, []string{
		"req",
		"-H", "Accept: text/html, application/json",
		"-H", "X-Tag: a,b",
	}, args)

	require.NoError(t, cmd.ParseFlags(args[1:]))
	got, err := cmd.Flags().GetStringArray("header")
	require.NoError(t, err)
	assert.Equal(t, []string{"Accept: text/html, application/json", "X-Tag: a,b"}, got)
}

func TestBuiltCommand_ToArgs_PositionalArgs(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "name", Type: "string"})
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("name", "prod")
	bc.Args = []string{"pos1", "pos2"}
	assert.Equal(t, []string{"run", "deploy", "--name", "prod", "pos1", "pos2"}, bc.ToArgs())
}

func TestBuiltCommand_String(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "name", Type: "string"})
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("name", "prod")
	assert.Equal(t, "mycli run deploy --name prod", bc.String())
}

func TestBuiltCommand_ToArgs_BoolDefaultTrue(t *testing.T) {
	tests := []struct {
		name      string
		shorthand string
		val       string
		wantArgs  []string
	}{
		{"long toggled off", "", "false", []string{"run", "deploy", "--color=false"}},
		{"short toggled off", "c", "false", []string{"run", "deploy", "-c=false"}},
		{"true matches default and is omitted", "c", "true", []string{"run", "deploy"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := leafNode(tree.FlagInfo{
				Name:      "color",
				Shorthand: tt.shorthand,
				Type:      "bool",
				DefValue:  "true",
			})
			bc := builder.NewBuiltCommand(node)
			bc.SetFlag("color", tt.val)
			assert.Equal(t, tt.wantArgs, bc.ToArgs())
		})
	}
}

func TestBuiltCommand_ToArgs_CountFlag(t *testing.T) {
	tests := []struct {
		name      string
		shorthand string
		val       string
		wantArgs  []string
	}{
		{"short count 1", "v", "1", []string{"run", "deploy", "-v"}},
		{"short count 2", "v", "2", []string{"run", "deploy", "-vv"}},
		{"short count 3", "v", "3", []string{"run", "deploy", "-vvv"}},
		{"short count 4", "v", "4", []string{"run", "deploy", "-vvvv"}},
		{"short count 5 uses assignment", "v", "5", []string{"run", "deploy", "-v=5"}},
		{"long count 1", "", "1", []string{"run", "deploy", "--verbose"}},
		{"long count 3 uses assignment", "", "3", []string{"run", "deploy", "--verbose=3"}},
		{"zero omitted", "v", "0", []string{"run", "deploy"}},
		{"invalid omitted", "v", "abc", []string{"run", "deploy"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := leafNode(tree.FlagInfo{
				Name:      "verbose",
				Shorthand: tt.shorthand,
				Type:      "count",
			})
			bc := builder.NewBuiltCommand(node)
			bc.SetFlag("verbose", tt.val)
			assert.Equal(t, tt.wantArgs, bc.ToArgs())
		})
	}
}

func TestBuiltCommand_ToArgs_NoOptDefVal(t *testing.T) {
	node := leafNode(
		tree.FlagInfo{Name: "format", Shorthand: "f", Type: "string", NoOptDefVal: "json"},
		tree.FlagInfo{Name: "empty-opt", Shorthand: "e", Type: "string", NoOptDefVal: "auto"},
	)
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("format", "yaml")
	bc.SetFlag("empty-opt", "")
	assert.Equal(t, []string{"run", "deploy", "-f=yaml", "--empty-opt="}, bc.ToArgs())
}

func TestBuiltCommand_String_QuotesValuesWithSpaces(t *testing.T) {
	node := leafNode(tree.FlagInfo{Name: "msg", Type: "string"})
	bc := builder.NewBuiltCommand(node)
	bc.SetFlag("msg", "hello world")
	assert.Equal(t, `mycli run deploy --msg 'hello world'`, bc.String())
}

func TestBuiltCommand_String_POSIXShellQuoting(t *testing.T) {
	tests := []struct {
		name string
		val  string
		want string
	}{
		{"plain word", "prod", "mycli run deploy --msg prod"},
		{"safe punctuation", "user@host:8080/a,b=1+2%._-", "mycli run deploy --msg user@host:8080/a,b=1+2%._-"},
		{"leading equals", "=ls", "mycli run deploy --msg '=ls'"},
		{"empty string", "", "mycli run deploy --msg ''"},
		{"spaces", "hello world", "mycli run deploy --msg 'hello world'"},
		{"single quote", "it's fine", `mycli run deploy --msg 'it'\''s fine'`},
		{"dollar expansion", "$HOME", "mycli run deploy --msg '$HOME'"},
		{"command substitution", "$(whoami)", "mycli run deploy --msg '$(whoami)'"},
		{"backticks", "`id`", "mycli run deploy --msg '`id`'"},
		{"glob star", "*.go", "mycli run deploy --msg '*.go'"},
		{"glob question", "file?.txt", "mycli run deploy --msg 'file?.txt'"},
		{"semicolon injection", "a; rm -rf /", "mycli run deploy --msg 'a; rm -rf /'"},
		{"pipe and redirect", "a|b>c", "mycli run deploy --msg 'a|b>c'"},
		{"tilde", "~/config", "mycli run deploy --msg '~/config'"},
		{"hash comment", "#tag", "mycli run deploy --msg '#tag'"},
		{"bang history", "hello!", "mycli run deploy --msg 'hello!'"},
		{"double quotes", `say "hi"`, `mycli run deploy --msg 'say "hi"'`},
		{"backslash", `a\b`, `mycli run deploy --msg 'a\b'`},
		{"newline", "line1\nline2", "mycli run deploy --msg 'line1\nline2'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := leafNode(tree.FlagInfo{Name: "msg", Type: "string"})
			bc := builder.NewBuiltCommand(node)
			bc.SetFlag("msg", tt.val)
			assert.Equal(t, tt.want, bc.String())
		})
	}
}

func TestBuiltCommand_ToArgs_RoundTripWithCobraPflag(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	deploy := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().CountP("verbose", "v", "verbosity")
	deploy.Flags().Count("level", "long-only count")
	deploy.Flags().BoolP("color", "c", true, "enable color")
	deploy.Flags().Bool("dry-run", false, "dry run")
	deploy.Flags().String("prefix", "default", "prefix")
	deploy.Flags().StringP("output", "o", "", "output format")
	deploy.Flags().Lookup("output").NoOptDefVal = "json"
	root.AddCommand(deploy)

	treeRoot := tree.BuildTree(root, tree.BuildOptions{})
	require.Len(t, treeRoot.Children, 1)
	bc := builder.NewBuiltCommand(treeRoot.Children[0])
	bc.SetFlag("verbose", "3")
	bc.SetFlag("level", "2")
	bc.SetFlag("color", "false")
	bc.SetFlag("dry-run", "true")
	bc.SetFlag("prefix", "")
	bc.SetFlag("output", "yaml")

	// Strip subcommand name ("deploy") and feed flag args straight to pflag.
	args := bc.ToArgs()
	require.Equal(t, "deploy", args[0])
	require.NoError(t, deploy.ParseFlags(args[1:]))
	assert.Empty(t, deploy.Flags().Args(), "no flag value should leak as a positional arg")

	v, err := deploy.Flags().GetCount("verbose")
	require.NoError(t, err)
	assert.Equal(t, 3, v)

	lvl, err := deploy.Flags().GetCount("level")
	require.NoError(t, err)
	assert.Equal(t, 2, lvl)

	color, err := deploy.Flags().GetBool("color")
	require.NoError(t, err)
	assert.False(t, color)

	dryRun, err := deploy.Flags().GetBool("dry-run")
	require.NoError(t, err)
	assert.True(t, dryRun)

	prefix, err := deploy.Flags().GetString("prefix")
	require.NoError(t, err)
	assert.Equal(t, "", prefix)
	assert.True(t, deploy.Flags().Changed("prefix"))

	output, err := deploy.Flags().GetString("output")
	require.NoError(t, err)
	assert.Equal(t, "yaml", output)
}

func TestBuiltCommand_UnsetRequiredFlags(t *testing.T) {
	node := leafNode(
		tree.FlagInfo{Name: "name", Type: "string", Required: true},
		tree.FlagInfo{Name: "region", Type: "string", Required: true},
		tree.FlagInfo{Name: "verbose", Type: "bool"},
	)
	bc := builder.NewBuiltCommand(node)

	assert.ElementsMatch(t, []string{"name", "region"}, bc.UnsetRequiredFlags())
	assert.False(t, bc.IsValid())

	bc.SetFlag("name", "prod")
	assert.Equal(t, []string{"region"}, bc.UnsetRequiredFlags())
	assert.False(t, bc.IsValid())

	bc.SetFlag("region", "us")
	assert.Empty(t, bc.UnsetRequiredFlags())
	assert.True(t, bc.IsValid())
}

func TestBuiltCommand_IsValid_NoRequiredFlags(t *testing.T) {
	bc := builder.NewBuiltCommand(leafNode(tree.FlagInfo{Name: "opt", Type: "string"}))
	assert.True(t, bc.IsValid())
}

func TestBuiltCommand_UnsetRequiredFlags_IncludesInherited(t *testing.T) {
	root := &cobra.Command{Use: "mycli"}
	root.PersistentFlags().String("token", "", "auth token")
	require.NoError(t, root.MarkPersistentFlagRequired("token"))
	deploy := &cobra.Command{
		Use:  "deploy",
		RunE: func(_ *cobra.Command, _ []string) error { return nil },
	}
	deploy.Flags().String("name", "", "deployment name")
	require.NoError(t, deploy.MarkFlagRequired("name"))
	root.AddCommand(deploy)

	treeRoot := tree.BuildTree(root, tree.BuildOptions{})
	require.Len(t, treeRoot.Children, 1)
	bc := builder.NewBuiltCommand(treeRoot.Children[0])

	assert.Equal(t, []string{"name", "token"}, bc.UnsetRequiredFlags())
	assert.False(t, bc.IsValid())

	bc.SetFlag("name", "prod")
	assert.Equal(t, []string{"token"}, bc.UnsetRequiredFlags())
	assert.False(t, bc.IsValid())

	bc.SetFlag("token", "secret")
	assert.Empty(t, bc.UnsetRequiredFlags())
	assert.True(t, bc.IsValid())
}

func TestBuiltCommand_UnsetRequiredFlags_IncludesHiddenWhenPresent(t *testing.T) {
	node := &tree.CommandNode{
		Name:     "deploy",
		FullPath: []string{"mycli", "deploy"},
		Runnable: true,
		Flags: []tree.FlagInfo{
			{Name: "secret", Type: "string", Required: true, Hidden: true},
		},
	}
	bc := builder.NewBuiltCommand(node)
	assert.Equal(t, []string{"secret"}, bc.UnsetRequiredFlags())
	assert.False(t, bc.IsValid())
}

func TestBuiltCommand_FlagGroupErrors(t *testing.T) {
	baseNode := func() *tree.CommandNode {
		return &tree.CommandNode{
			Name:     "deploy",
			FullPath: []string{"mycli", "deploy"},
			Runnable: true,
			Flags: []tree.FlagInfo{
				{Name: "user", Type: "string"},
				{Name: "pass", Type: "string"},
				{Name: "json", Type: "bool"},
				{Name: "yaml", Type: "bool"},
				{Name: "file", Type: "string"},
				{Name: "url", Type: "string"},
			},
			RequiredTogether:  [][]string{{"user", "pass"}},
			MutuallyExclusive: [][]string{{"json", "yaml"}},
			OneRequired:       [][]string{{"file", "url"}},
		}
	}

	t.Run("one required unsatisfied blocks IsValid", func(t *testing.T) {
		bc := builder.NewBuiltCommand(baseNode())
		errs := bc.FlagGroupErrors()
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "one required")
		assert.False(t, bc.IsValid())
	})

	t.Run("required together partially set reports missing peer", func(t *testing.T) {
		bc := builder.NewBuiltCommand(baseNode())
		bc.SetFlag("file", "app.yaml")
		bc.SetFlag("user", "alice")
		errs := bc.FlagGroupErrors()
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "required together")
		assert.Contains(t, errs[0], "pass")
		assert.False(t, bc.IsValid())

		bc.SetFlag("pass", "secret")
		assert.Empty(t, bc.FlagGroupErrors())
		assert.True(t, bc.IsValid())
	})

	t.Run("mutually exclusive flags both set reports error", func(t *testing.T) {
		bc := builder.NewBuiltCommand(baseNode())
		bc.SetFlag("url", "https://example.com")
		bc.SetFlag("json", "true")
		bc.SetFlag("yaml", "true")
		errs := bc.FlagGroupErrors()
		require.Len(t, errs, 1)
		assert.Contains(t, errs[0], "mutually exclusive")
		assert.False(t, bc.IsValid())

		bc.UnsetFlag("yaml")
		assert.Empty(t, bc.FlagGroupErrors())
		assert.True(t, bc.IsValid())
	})
}

func TestBuiltCommand_ToArgs_DashPrefixedPositionalArgs(t *testing.T) {
	t.Run("dash-prefixed arg inserts -- separator", func(t *testing.T) {
		root := &cobra.Command{Use: "mycli"}
		cmd := &cobra.Command{
			Use:  "set [key] [value]",
			Args: cobra.ExactArgs(2),
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		}
		cmd.Flags().BoolP("verbose", "v", false, "verbose")
		root.AddCommand(cmd)

		node := tree.BuildTree(root, tree.BuildOptions{}).Children[0]
		bc := builder.NewBuiltCommand(node)
		bc.SetFlag("verbose", "true")
		bc.Args = []string{"-weird", "hello world"}

		args := bc.ToArgs()
		assert.Equal(t, []string{"set", "-v", "--", "-weird", "hello world"}, args)
		assert.Equal(t, "mycli set -v -- -weird 'hello world'", bc.String())

		// Round-trip through pflag: "-weird" must be parsed as a positional arg, not a flag.
		require.NoError(t, cmd.ParseFlags(args[1:]))
		assert.Equal(t, []string{"-weird", "hello world"}, cmd.Flags().Args())
	})

	t.Run("bare dash stdin convention does not insert --", func(t *testing.T) {
		bc := builder.NewBuiltCommand(leafNode())
		bc.Args = []string{"-"}
		assert.Equal(t, []string{"run", "deploy", "-"}, bc.ToArgs())
	})

	t.Run("DisableFlagParsing skips -- separator so passthrough args stay literal", func(t *testing.T) {
		root := &cobra.Command{Use: "mycli"}
		wrap := &cobra.Command{
			Use:                "exec [args...]",
			DisableFlagParsing: true,
			RunE:               func(_ *cobra.Command, _ []string) error { return nil },
		}
		root.AddCommand(wrap)

		node := tree.BuildTree(root, tree.BuildOptions{}).Children[0]
		bc := builder.NewBuiltCommand(node)
		bc.Args = []string{"-it", "bash"}
		assert.Equal(t, []string{"exec", "-it", "bash"}, bc.ToArgs())
	})
}

func TestBuiltCommand_ArgsError(t *testing.T) {
	t.Run("enforces Cobra ArgsValidator", func(t *testing.T) {
		root := &cobra.Command{Use: "demo"}
		setCmd := &cobra.Command{
			Use:  "set [key] [value]",
			Args: cobra.ExactArgs(2),
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		}
		root.AddCommand(setCmd)

		node := tree.BuildTree(root, tree.BuildOptions{}).Children[0]
		bc := builder.NewBuiltCommand(node)
		assert.Error(t, bc.ArgsError())
		assert.False(t, bc.IsValid())

		bc.Args = []string{"key1"}
		assert.Error(t, bc.ArgsError())
		assert.False(t, bc.IsValid())

		bc.Args = []string{"key1", "val1"}
		assert.NoError(t, bc.ArgsError())
		assert.True(t, bc.IsValid())
	})

	t.Run("enforces angle-bracket required args when ArgsValidator is nil", func(t *testing.T) {
		root := &cobra.Command{Use: "demo"}
		cpCmd := &cobra.Command{
			Use:  "cp <src> <dst>",
			RunE: func(_ *cobra.Command, _ []string) error { return nil },
		}
		root.AddCommand(cpCmd)

		node := tree.BuildTree(root, tree.BuildOptions{}).Children[0]
		bc := builder.NewBuiltCommand(node)
		assert.Error(t, bc.ArgsError())
		assert.False(t, bc.IsValid())

		bc.Args = []string{"a.txt", "b.txt"}
		assert.NoError(t, bc.ArgsError())
		assert.True(t, bc.IsValid())
	})
}
