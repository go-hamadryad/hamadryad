//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
)

// ownGroup makes a cancelled context kill the child's whole process tree:
// taskkill /T ends the tree rooted at the pid, /F forces it. If taskkill fails
// the child alone is killed, as exec.CommandContext would.
//
// Cancel must not read c.ProcessState: os/exec calls it from the context
// goroutine (watchCtx, exec.go) while Wait writes that field, a data race that
// would not close the window anyway. Residual window, not closed: Windows
// reserves a pid only while some handle to the process is open, and os.Process
// closes its handle when Wait returns, so a cancellation arriving in the
// milliseconds after the child was reaped and before taskkill starts could name
// a reused pid. A Job Object would close it (and kill the tree if gen itself
// dies) but needs hand-declared JOBOBJECT_EXTENDED_LIMIT_INFORMATION layouts
// that cannot be run or tested from here, so it is left to a Windows CI run.
func ownGroup(c *exec.Cmd) {
	c.Cancel = func() error {
		if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run(); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
}

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles on Windows, so gen alone holds the lock.
func holdLock(*exec.Cmd, []*os.File) {}
