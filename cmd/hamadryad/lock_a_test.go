package main

import (
	"bytes"
	"context"
	"testing"
)

// A free module lock is returned as a lock, with no error and no waiting line.
// This file sorts before the other test files on purpose: go runs the tests in
// file order, and a guard that failed to return the lock would crash the tests
// that call generate with a nil dereference before any assertion could say what
// the guard is for.
func TestAFreeModLockIsTakenAtOnceAndSilently(t *testing.T) {
	skipIfFcntlLocks(t)
	isolateCache(t)
	var out bytes.Buffer
	l, err := acquireModLock(context.Background(), &out, t.TempDir(), t.TempDir())
	if err != nil || l == nil {
		t.Fatalf("a free module lock must be taken: %v %v", l, err)
	}
	l.Release()
	if out.Len() != 0 {
		t.Fatalf("a free lock must not say it waits: %q", out.String())
	}
}
