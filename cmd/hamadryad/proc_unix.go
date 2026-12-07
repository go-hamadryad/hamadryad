//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// ownGroup puts the child in a process group of its own and makes a cancelled
// context kill the whole group: `go test` runs the compiled test binary as a
// grandchild, which exec.CommandContext's default kill (the child only) leaves
// running. Signalling the negative pid reaches every member (kill(2)).
//
// The kill is sent only while the child has not been waited on: once Wait has
// reaped it, its pid may name an unrelated process or group. Signal 0 on the
// os.Process answers os.ErrProcessDone from that point on. That state is kept
// by os.Process under its own lock, so unlike a read of c.ProcessState (which
// Wait writes while os/exec runs Cancel on another goroutine) the check is
// race-free. A window remains between it and kill(2): the pid is still
// reserved as a process group id while any member of the group lives, so only
// a child that reaped itself alone, with no descendants, can leave it reusable.
func ownGroup(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if err := c.Process.Signal(syscall.Signal(0)); err != nil {
			return os.ErrProcessDone
		}
		return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
}

// holdLock gives the child the lock files as its descriptors 3 (and 4 where gen
// holds two). The lock is on the open file description, so it is held until the
// last process that has the descriptor (the child and what it started, which
// keep it across exec) exits, even if gen is killed first.
func holdLock(c *exec.Cmd, fs []*os.File) { c.ExtraFiles = fs }
