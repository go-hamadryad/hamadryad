//go:build unix && !solaris && !illumos && !aix

package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

// failCacheOpen makes the open of a lock file (never the directory) fail with e.
func failCacheOpen(t *testing.T, e error) {
	t.Helper()
	old := osOpenFile
	t.Cleanup(func() { osOpenFile = old })
	osOpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
		if strings.HasSuffix(name, lockSuffix) {
			return nil, &os.PathError{Op: "open", Path: name, Err: e}
		}
		return old(name, flag, perm)
	}
}

// A transient failure on the cache file (descriptors, space, I/O) must refuse:
// a run that skipped the cache file for it could let another take the cache
// file alone (a transient ENOLCK on the directory) beside it.
func TestGenLockTransientCacheOpenFailureRefuses(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	for _, e := range []error{syscall.EMFILE, syscall.ENFILE, syscall.ENOSPC, syscall.EIO, syscall.EINTR} {
		t.Run(e.Error(), func(t *testing.T) {
			isolateCache(t)
			failCacheOpen(t, e)
			if l, err := acquireGenLock(t.TempDir()); err == nil {
				l.Release()
				t.Fatalf("%v on the cache file must refuse", e)
			}
		})
	}
}

// A cache that cannot be written for a lasting reason leaves the directory flock
// alone to serve.
func TestGenLockLastingCacheOpenFailureProceedsOnTheDirectory(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	for _, e := range []error{syscall.EROFS, syscall.EACCES, syscall.EPERM} {
		t.Run(e.Error(), func(t *testing.T) {
			isolateCache(t)
			failCacheOpen(t, e)
			l, err := acquireGenLock(t.TempDir())
			if err != nil {
				t.Fatalf("%v: gen must work on the directory flock alone: %v", e, err)
			}
			defer l.Release()
			if len(l.files()) != 1 {
				t.Fatalf("want the directory alone, got %d", len(l.files()))
			}
		})
	}
}

// A cache on a file system without locks (HOME on NFS, lockd unreachable) is
// unusable, not a refusal, while the directory flock works; with both
// unsupported nothing excludes, so it refuses.
func TestGenLockCacheOnAFileSystemWithoutLocks(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	for _, e := range []error{syscall.ENOLCK, syscall.ENOTSUP, syscall.EOPNOTSUPP} {
		t.Run(e.Error(), func(t *testing.T) {
			isolateCache(t)
			old := cacheLockFile
			t.Cleanup(func() { cacheLockFile = old })
			cacheLockFile = func(*os.File) error { return e }
			d := t.TempDir()
			l, err := acquireGenLock(d)
			if err != nil {
				t.Fatalf("%v on the cache: the directory flock alone must serve: %v", e, err)
			}
			if len(l.files()) != 1 {
				t.Fatalf("want the directory alone, got %d", len(l.files()))
			}
			if l2, err := acquireGenLock(d); err == nil {
				l2.Release()
				t.Fatal("the directory flock does not exclude a second run")
			}
			l.Release()

			oldDir := dirLockFile
			t.Cleanup(func() { dirLockFile = oldDir })
			dirLockFile = func(*os.File) error { return e }
			if l3, err := acquireGenLock(t.TempDir()); err == nil {
				l3.Release()
				t.Fatal("nothing can lock, yet gen went on")
			}
		})
	}
}

// Another failure of the cache lock call, and a holder, still refuse.
func TestGenLockCacheLockFailureRefuses(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	isolateCache(t)
	old := cacheLockFile
	t.Cleanup(func() { cacheLockFile = old })
	cacheLockFile = func(*os.File) error { return syscall.EIO }
	if l, err := acquireGenLock(t.TempDir()); err == nil {
		l.Release()
		t.Fatal("EIO on the cache lock must refuse")
	}
}
