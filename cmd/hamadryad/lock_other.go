//go:build !unix && !windows

package main

import "os"

// lockFile cannot lock here: the file is opened but nothing excludes a second
// gen on this platform.
func lockFile(*os.File) error { return nil }

func unlockFile(*os.File) error { return nil }

const usesCacheFile = false

// acquireGenLock cannot exclude a second gen on this platform: it returns a
// lock that holds nothing.
func acquireGenLock(string) (*heldLock, error) { return &heldLock{}, nil }

// tryModLock likewise holds nothing.
func tryModLock(string, string) (*heldLock, error) { return &heldLock{}, nil }
