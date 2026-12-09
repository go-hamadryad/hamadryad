package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// modLockSuffix ends the module lock file's name, beside the package locks.
const modLockSuffix = ".modlock"

// modLockPoll is how often a waiting gen retries the module lock.
var modLockPoll = 50 * time.Millisecond

// modLockFile is lockFile, a seam for the tests.
var modLockFile = lockFile

// acquireModLock takes the kernel lock of the module rooted at modRoot, for the
// gen on the package directory pkgDir (whose package lock the caller holds).
// Every package of a module shares go.mod and go.sum, which an update may
// rewrite and which a failing gen restores from a snapshot, so two gens on
// different packages of one module must not overlap: neither the cmd/go tools
// (they do not lock go.mod across processes) nor the package lock keep them
// apart. Unlike the package lock, which refuses a second gen on the same
// directory, this one WAITS: gens on distinct packages are legitimate and only
// need to take turns. It gives up when ctx ends, and says once on errOut that it
// is waiting. Always taken after the package lock, which never waits, so no two
// gens can hold one and wait for the other.
//
// Like the package lock, it does not depend on the user cache: tryModLock locks
// the module root directory itself on the flock platforms and the cache file as
// well when there is a usable one (see tryModLock). The lock is NOT handed to
// the child process: it is held for as long as this gen runs and dropped with
// it, so a background process or an orphaned `go test` left behind by an update
// cannot keep other packages' gens waiting for ever. (The package lock is
// handed over, and does outlive a killed gen; it only refuses, never waits.)
//
// The wait is not FIFO: when several gens wait, whichever polls first after a
// release takes the lock. Each only needs its turn, and a gen is short.
func acquireModLock(ctx context.Context, errOut io.Writer, pkgDir, modRoot string) (*heldLock, error) {
	said := false
	for {
		l, err := tryModLock(pkgDir, modRoot)
		if err == nil {
			return l, nil
		}
		if !errors.Is(err, errLocked) {
			return nil, err
		}
		// The object actually held, so that lsof or fuser on it finds the holder.
		name := modRoot
		var le *lockedError
		if errors.As(err, &le) {
			name = le.object
		}
		if !said {
			said = true
			fmt.Fprintf(errOut, "hamadryad gen: waiting for another gen on this module (%s is locked; lsof or fuser on it names the holder)\n", name)
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("gen: waiting for another gen on this module (%s): %w", name, ctx.Err())
		case <-time.After(modLockPoll):
		}
	}
}

// lockedError is errLocked naming the object the holder has locked: a lock file
// or a directory.
type lockedError struct{ object string }

func (e *lockedError) Error() string { return e.object + " is locked" }
func (e *lockedError) Unwrap() error { return errLocked }

// moduleCacheFile takes the module's cache lock file (identity-keyed, suffix
// modLockSuffix). A holder is errLocked; any other failure is returned with its
// cause wrapped, for tryModLock to judge whether the cache is merely unusable.
func moduleCacheFile(modRoot string) (*heldLock, error) {
	p, err := lockPathWith(modRoot, modLockSuffix)
	if err != nil {
		return nil, err
	}
	f, err := osOpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := modLockFile(f); err != nil {
		f.Close()
		if errors.Is(err, errLocked) {
			return nil, &lockedError{object: p}
		}
		return nil, fmt.Errorf("gen: lock %s: %w", p, err)
	}
	return &heldLock{f: f}, nil
}
