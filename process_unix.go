//go:build !windows
// +build !windows

package devtool

import "syscall"

// setupProcessGroup configures the process to run in its own process group
// on Unix-like systems (Linux, macOS, FreeBSD, etc.), allowing us to kill
// the entire process tree reliably.
func (p *managedProcess) setupProcessGroup() {
	p.command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
