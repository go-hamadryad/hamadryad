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
	for _, e := range []error{syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.EBADF} {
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

// ENOLCK on the cache lock can be transient, so it refuses, naming the cache file,
// even though the directory flock would have worked.
func TestGenLockCacheENOLCKRefuses(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	isolateCache(t)
	old := cacheLockFile
	t.Cleanup(func() { cacheLockFile = old })
	cacheLockFile = func(*os.File) error { return syscall.ENOLCK }
	d := t.TempDir()
	l, err := acquireGenLock(d)
	if err == nil {
		l.Release()
		t.Fatal("ENOLCK on the cache lock must refuse")
	}
	if !strings.Contains(err.Error(), lockSuffix) || !strings.Contains(err.Error(), "file system") {
		t.Fatalf("the refusal must name the cache file and its file system: %v", err)
	}
	// The refusal released everything: the directory is lockable again.
	cacheLockFile = old
	l, err = acquireGenLock(d)
	if err != nil {
		t.Fatalf("a refusal must not leave a lock behind: %v", err)
	}
	l.Release()
}

// Run B takes the cache lock and gets ENOLCK on the directory: it holds the cache
// alone. Run A gets ENOLCK on the cache: it must refuse, so the two never run at once.
func TestGenLockAsymmetricENOLCKNeverRunsTwo(t *testing.T) {
	if usesCacheFile {
		t.Skip("this platform always uses the cache file")
	}
	isolateCache(t)
	d := t.TempDir()

	oldDir := dirLockFile
	dirLockFile = func(*os.File) error { return syscall.ENOLCK }
	b, err := acquireGenLock(d)
	dirLockFile = oldDir
	if err != nil {
		t.Fatalf("run B must hold the cache alone: %v", err)
	}
	defer b.Release()

	oldCache := cacheLockFile
	t.Cleanup(func() { cacheLockFile = oldCache })
	cacheLockFile = func(*os.File) error { return syscall.ENOLCK }
	if a, err := acquireGenLock(d); err == nil {
		a.Release()
		t.Fatal("run A ran beside run B")
	}
	cacheLockFile = oldCache
	if a, err := acquireGenLock(d); err == nil {
		a.Release()
		t.Fatal("run A ran beside run B through the cache file")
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
