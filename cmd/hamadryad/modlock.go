package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// modLockSuffix ends the module lock file's name, beside the package locks.
const modLockSuffix = ".modlock"

// modLockPoll is how often a waiting gen retries the module lock.
var modLockPoll = 50 * time.Millisecond

// modLockFile is lockFile, a seam for the tests.
var modLockFile = lockFile

// acquireModLock takes the kernel lock of the module rooted at modRoot, keyed by
// the directory's identity like the package lock (see lockPath). Every package of
// a module shares go.mod and go.sum, which an update may rewrite and which a
// failing gen restores from a snapshot, so two gens on different packages of one
// module must not overlap: neither the cmd/go tools (they do not lock go.mod
// across processes) nor the package lock keep them apart. Unlike the package
// lock, which refuses a second gen on the same directory, this one WAITS: gens
// on distinct packages are legitimate and only need to take turns. It gives up
// when ctx ends. Always taken after the package lock, which never waits, so no
// two gens can hold one and wait for the other.
func acquireModLock(ctx context.Context, modRoot string) (*heldLock, error) {
	p, err := lockPathWith(modRoot, modLockSuffix)
	if err != nil {
		return nil, err
	}
	f, err := osOpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	for {
		err := modLockFile(f)
		if err == nil {
			return &heldLock{f: f}, nil
		}
		if !errors.Is(err, errLocked) {
			f.Close()
			return nil, fmt.Errorf("gen: lock %s: %w", p, err)
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, fmt.Errorf("gen: waiting for another gen on this module (%s): %w", p, ctx.Err())
		case <-time.After(modLockPoll):
		}
	}
}
