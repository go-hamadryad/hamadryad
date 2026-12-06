//go:build windows

package main

import (
	"os/exec"
	"strconv"
)

// ownGroup makes a cancelled context kill the child's whole process tree:
// taskkill /T ends the tree rooted at the pid, /F forces it. If taskkill fails
// the child alone is killed, as exec.CommandContext would.
func ownGroup(c *exec.Cmd) {
	c.Cancel = func() error {
		if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run(); err != nil {
			return c.Process.Kill()
		}
		return nil
	}
}
