package explore

import "github.com/spf13/cobra"

// Option configures the explorer behavior.
type Option func(*config)

type config struct {
	binaryName string
	themeName  string
	showHidden bool
	excludeCmd *cobra.Command
}

func defaultConfig() config {
	return config{}
}

// WithBinaryName overrides the binary name displayed in the TUI and emitted in
// assembled commands. By default, the root command's Name() is used.
func WithBinaryName(name string) Option {
	return func(c *config) {
		c.binaryName = name
	}
}

// WithThemeName selects a registered theme preset by name (for example
// "dark", "light", "dracula", or "nord"). Unknown names fall back to automatic
// terminal background detection (defaulting to "dark"). Additional presets can
// be registered by contributors.
func WithThemeName(name string) Option {
	return func(c *config) {
		c.themeName = name
	}
}

// WithLightTheme uses the built-in light theme. It is shorthand for
// WithThemeName("light").
func WithLightTheme() Option {
	return func(c *config) {
		c.themeName = "light"
	}
}

// WithShowHidden makes hidden commands visible in the tree.
func WithShowHidden(show bool) Option {
	return func(c *config) {
		c.showHidden = show
	}
}
