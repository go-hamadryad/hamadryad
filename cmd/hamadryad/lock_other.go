//go:build !unix && !windows

package main

import "os"

// lockFile cannot lock here: the file is opened but nothing excludes a second
// gen on this platform.
func lockFile(*os.File) error { return nil }

func unlockFile(*os.File) error { return nil }
