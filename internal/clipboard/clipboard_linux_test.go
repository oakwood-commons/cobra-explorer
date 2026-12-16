//go:build linux

package clipboard

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSelectLinuxCommand(t *testing.T) {
	has := func(installed ...string) func(string) (string, error) {
		set := make(map[string]bool, len(installed))
		for _, name := range installed {
			set[name] = true
		}
		return func(name string) (string, error) {
			if set[name] {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		}
	}
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}

	tests := []struct {
		name      string
		env       map[string]string
		installed []string
		want      string
	}{
		{
			name:      "wayland session prefers wl-copy",
			env:       map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"},
			installed: []string{"wl-copy", "xclip"},
			want:      "wl-copy",
		},
		{
			name:      "x11 session skips wl-copy even when installed",
			env:       map[string]string{"DISPLAY": ":0"},
			installed: []string{"wl-copy", "xclip"},
			want:      "xclip",
		},
		{
			name:      "x11 falls back to xsel",
			env:       map[string]string{"DISPLAY": ":0"},
			installed: []string{"xsel"},
			want:      "xsel",
		},
		{
			name:      "wsl uses clip.exe",
			env:       map[string]string{"WSL_DISTRO_NAME": "Ubuntu"},
			installed: []string{"wl-copy", "xclip", "clip.exe"},
			want:      "clip.exe",
		},
		{
			name:      "wslg prefers win32yank.exe over wl-copy and clip.exe",
			env:       map[string]string{"WSL_DISTRO_NAME": "Ubuntu", "WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"},
			installed: []string{"wl-copy", "xclip", "clip.exe", "win32yank.exe"},
			want:      "win32yank.exe",
		},
		{
			name:      "wslg prefers clip.exe over wl-copy and xclip",
			env:       map[string]string{"WSL_INTEROP": "/run/WSL/1_interop", "WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"},
			installed: []string{"wl-copy", "xclip", "clip.exe"},
			want:      "clip.exe",
		},
		{
			name:      "headless ssh returns empty even when binaries exist",
			env:       map[string]string{},
			installed: []string{"wl-copy", "xclip", "xsel"},
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := selectLinuxCommand(env(tt.env), has(tt.installed...))
			assert.Equal(t, tt.want, got)
		})
	}
}
