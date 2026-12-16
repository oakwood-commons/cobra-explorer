//go:build linux

package clipboard

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

type linuxClipboard struct {
	cmd string
}

func newPlatformClipboard() Clipboard {
	return &linuxClipboard{
		cmd: selectLinuxCommand(os.Getenv, exec.LookPath),
	}
}

// selectLinuxCommand chooses a clipboard helper appropriate for the active
// session environment rather than picking whichever binary happens to be
// installed (e.g. wl-copy fails on X11; xclip/xsel fail without DISPLAY).
// On WSL (including WSLg, which sets WAYLAND_DISPLAY and DISPLAY), Windows
// clipboard tools are preferred over the flaky WSLg clipboard bridge.
func selectLinuxCommand(getenv func(string) string, lookPath func(string) (string, error)) string {
	var candidates []string
	if getenv("WSL_DISTRO_NAME") != "" || getenv("WSL_INTEROP") != "" {
		// Prefer win32yank.exe (UTF-8 clean) over clip.exe (reads OEM codepage).
		candidates = append(candidates, "win32yank.exe", "clip.exe")
	}
	if getenv("WAYLAND_DISPLAY") != "" {
		candidates = append(candidates, "wl-copy")
	}
	if getenv("DISPLAY") != "" {
		candidates = append(candidates, "xclip", "xsel")
	}
	for _, candidate := range candidates {
		if _, err := lookPath(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func (c *linuxClipboard) Write(text string) error {
	if c.cmd == "" {
		return ErrUnavailable
	}

	ctx, cancel := context.WithTimeout(context.Background(), clipboardTimeout)
	defer cancel()

	var cmd *exec.Cmd
	switch c.cmd {
	case "win32yank.exe":
		cmd = exec.CommandContext(ctx, "win32yank.exe", "-i", "--crlf")
	case "clip.exe":
		// Note: clip.exe reads stdin using the active Windows OEM codepage.
		cmd = exec.CommandContext(ctx, "clip.exe")
	case "wl-copy":
		cmd = exec.CommandContext(ctx, "wl-copy")
	case "xclip":
		cmd = exec.CommandContext(ctx, "xclip", "-selection", "clipboard")
	case "xsel":
		cmd = exec.CommandContext(ctx, "xsel", "--clipboard", "--input")
	default:
		return ErrUnavailable
	}

	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func (c *linuxClipboard) Available() bool {
	return c.cmd != ""
}
