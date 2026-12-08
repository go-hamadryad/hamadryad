//go:build !unix && !windows

package main

import (
	"os"
	"os/exec"
)

// ownGroup is a no-op where there is no process group to signal: a cancelled
// context kills the child only. adopt runs after Start, release when the
// command is over; both do nothing here.
func ownGroup(*exec.Cmd) (adopt, release func()) { return func() {}, func() {} }

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles outside Unix, so gen alone holds the lock.
func holdLock(*exec.Cmd, []*os.File) {}
