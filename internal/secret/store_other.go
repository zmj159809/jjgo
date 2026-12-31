//go:build !windows && !darwin && !linux

package secret

// NewPlatformStore returns an unavailable store on unsupported platforms.
func NewPlatformStore() Store {
	return NewUnavailableStore("", "platform credential backend is unsupported")
}
