//go:build !unix && !windows

package main

import (
	"os"
	"os/exec"
)

// ownGroup is a no-op where there is no process group to signal: a cancelled
// context kills the child only.
func ownGroup(*exec.Cmd) {}

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles outside Unix, so gen alone holds the lock.
func holdLock(*exec.Cmd, []*os.File) {}
