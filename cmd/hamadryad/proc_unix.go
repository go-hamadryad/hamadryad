//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// ownGroup puts the child in a process group of its own and makes a cancelled
// context kill the whole group: `go test` runs the compiled test binary as a
// grandchild, which exec.CommandContext's default kill (the child only) leaves
// running. Signalling the negative pid reaches every member (kill(2)).
func ownGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
}
