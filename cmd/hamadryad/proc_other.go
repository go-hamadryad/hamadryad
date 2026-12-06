//go:build !unix && !windows

package main

import "os/exec"

// ownGroup is a no-op where there is no process group to signal: a cancelled
// context kills the child only.
func ownGroup(*exec.Cmd) {}
