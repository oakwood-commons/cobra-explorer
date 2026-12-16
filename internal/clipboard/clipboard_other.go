//go:build !darwin && !linux && !windows

package clipboard

type unavailableClipboard struct{}

func newPlatformClipboard() Clipboard {
	return &unavailableClipboard{}
}

func (c *unavailableClipboard) Write(_ string) error {
	return ErrUnavailable
}

func (c *unavailableClipboard) Available() bool {
	return false
}
