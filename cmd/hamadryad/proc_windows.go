//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
)

// ownGroup makes a cancelled context kill the child's whole process tree:
// taskkill /T ends the tree rooted at the pid, /F forces it. If taskkill fails
// the child alone is killed, as exec.CommandContext would. Nothing is sent once
// the child has been waited on (ProcessState is set): its pid may be reused.
func ownGroup(c *exec.Cmd) {
	c.Cancel = func() error {
		if c.ProcessState != nil {
			return os.ErrProcessDone
		}
		if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run(); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
}

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles on Windows, so gen alone holds the lock.
func holdLock(*exec.Cmd, *os.File) {}
