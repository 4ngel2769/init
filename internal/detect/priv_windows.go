//go:build windows

package detect

// init only installs on Linux; on other platforms this keeps the package
// buildable so the CLI can still explain that it is unsupported.
func isRoot() bool { return false }
