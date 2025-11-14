//go:build windows
// +build windows

package devtool

// setupProcessGroup is a no-op on Windows.
// Windows handles process termination differently - when a parent process
// is terminated, Windows automatically terminates child processes.
// This is the expected behavior on Windows and doesn't require explicit
// process group management like Unix systems.
func (p *managedProcess) setupProcessGroup() {
	// No-op on Windows - process management is handled by the OS
}
