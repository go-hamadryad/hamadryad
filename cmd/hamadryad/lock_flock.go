//go:build unix && !solaris && !illumos && !aix

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// lockFile takes an exclusive, non-blocking flock(2) on f. The lock belongs to
// the open file description, so a second open of the same file in this process
// conflicts as well, a child that inherits the descriptor shares it (it lives
// until the last holder closes or dies), and the kernel drops it when the last
// descriptor closes, even if the process is killed. errLocked reports a holder.
func lockFile(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return errLocked
		}
		return err
	}
}

// unlockFile has nothing to do: closing the descriptor releases the lock.
func unlockFile(*os.File) error { return nil }

// usesCacheFile reports whether acquireGenLock needs the lock file in the user
// cache directory (false here: the package directory is locked itself; the
// cache file is taken as well when it can be, and alone on a file system that
// cannot lock a directory, see dirLockUnsupported).
const usesCacheFile = false

// cacheLockFile is the lock taken on the cache file (a seam for tests).
var cacheLockFile = lockFile

// errCacheUnusable marks a cache lock file that cannot be had for a lasting
// reason: no cache directory, no permission to write there (EACCES, EPERM,
// EROFS), or a file system that does not support locks (ENOTSUP, EOPNOTSUPP,
// EBADF; not ENOLCK, which can be transient and refuses). It is not a holder, and not
// a reason to stop where the directory flock works. Any other failure (EMFILE,
// ENFILE, ENOSPC, EIO...) may be transient, and a run that skipped the cache
// file for one would leave the split open, so it refuses.
var errCacheUnusable = errors.New("cache lock unusable")

// cacheFileUnusable reports a failure to reach or open the cache file that
// errCacheUnusable covers.
func cacheFileUnusable(err error) bool {
	return errors.Is(err, errNoCacheDir) || errors.Is(err, syscall.EACCES) ||
		errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EROFS)
}

// acquireCacheFile takes the identity-keyed cache lock file (lockPath). A cache
// that is unusable (cacheFileUnusable, or a lock call the file system does not
// support: ENOTSUP, EOPNOTSUPP, EBADF) is reported as errCacheUnusable wrapping
// the cause; a holder is returned as is, and any other lock failure, ENOLCK
// included, refuses with an error naming the cache file.
func acquireCacheFile(dir string) (*heldLock, error) {
	p, err := lockPath(dir)
	if err != nil {
		if cacheFileUnusable(err) {
			return nil, fmt.Errorf("%w: %w", errCacheUnusable, err)
		}
		return nil, err
	}
	f, err := osOpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		if cacheFileUnusable(err) {
			return nil, fmt.Errorf("%w: %w", errCacheUnusable, err)
		}
		return nil, err
	}
	// Both a holder's refusal and a lock failure's name the cache file, the object
	// that refused: lsof or fuser on it finds the holder, which since an update
	// orphaned by a root-package gen holds this file and not the directory.
	var lockErr error // the lock call's own failure, not a holder
	l, err := lockWith(f, p, func(f *os.File) error {
		err := cacheLockFile(f)
		if err != nil && !errors.Is(err, errLocked) {
			lockErr = err
		}
		return err
	})
	var held *lockedError
	switch {
	case errors.As(err, &held):
		// A holder: name the directory it works in and the file that refused.
		return nil, fmt.Errorf("gen: another hamadryad gen, or a process it started, is running in %s (%w; lsof or fuser on it names the holder)", dir, held)
	case err == nil, lockErr == nil:
		return l, err // taken, or a failure that is not a lock's
	case cacheLockUnsupported(lockErr):
		// A cache on a file system that does not lock: acquireGenLock goes on with
		// the directory flock alone if that works, and refuses if neither can lock.
		return nil, fmt.Errorf("%w: %w", errCacheUnusable, err)
	}
	// Anything else, ENOLCK included, refuses: it can be transient (lock records
	// exhausted), and a run that went on without the cache lock could run beside
	// another that took the cache lock and lost the directory's to the same error.
	return nil, fmt.Errorf("gen: the cache's file system could not lock %s (for example HOME on NFS with lockd unreachable): %w", p, lockErr)
}

// cacheLockUnsupported reports an error that says the cache's file system does
// not support locks at all (not that a lock was momentarily unavailable: ENOLCK
// refuses, see acquireCacheFile).
func cacheLockUnsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, syscall.EBADF)
}

// tryModLock is one attempt at the module lock (see acquireModLock), built like
// acquireGenLock so that it needs no user cache: the module root directory is
// flocked, and the identity-keyed cache file (suffix modLockSuffix) as well when
// there is a usable one, taken first. A cache that is unusable (no HOME, a
// read-only cache, a file system without locks) is skipped; a file system that
// cannot lock a directory leaves the cache file alone; neither usable is an
// error. A holder on either is errLocked, after releasing what was taken.
//
// When the package directory is the module root, the package lock already holds
// that directory, and a second flock of it would wait on ourselves: only the
// cache file is taken then. The reverse (a gen on a subpackage holding the module
// lock while a gen on the root package starts) is refused by the root's package
// lock, which never waits, rather than made to wait.
func tryModLock(pkgDir, modRoot string) (*heldLock, error) {
	cache, cerr := moduleCacheFile(modRoot)
	if cerr != nil {
		if !cacheFileUnusable(cerr) && !cacheLockUnsupported(cerr) {
			return nil, cerr
		}
		cache = nil
	}
	same, serr := sameDirectory(pkgDir, modRoot)
	if serr != nil {
		if cache != nil {
			cache.Release()
		}
		return nil, serr
	}
	var d *os.File
	var derr error
	if !same {
		d, derr = lockModuleDir(modRoot)
	}
	switch {
	case derr == nil && d == nil && cache == nil:
		return &heldLock{}, nil // the package lock holds the directory; no cache
	case derr == nil && d == nil:
		return cache, nil
	case derr == nil && cache == nil:
		return &heldLock{f: d}, nil
	case derr == nil:
		return &heldLock{f: d, also: cache.f}, nil
	}
	if dirLockUnsupported(derr) && cache != nil {
		return cache, nil // this file system cannot lock a directory
	}
	if cache != nil {
		cache.Release()
	}
	switch {
	case errors.Is(derr, errLocked):
		return nil, &lockedError{object: modRoot}
	case dirLockUnsupported(derr):
		return nil, cerr // nothing can lock here: say why the cache is unusable
	}
	return nil, fmt.Errorf("gen: lock %s: %w", modRoot, derr)
}

// lockModuleDir opens the module root read-only and flocks it.
func lockModuleDir(modRoot string) (*os.File, error) {
	f, err := osOpenFile(modRoot, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	if err := dirLockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// sameDirectory reports that a and b are one directory (by identity).
// A directory whose identity cannot be read is an error, not "another
// directory": taking it for another one would flock the module root a second
// time and wait on our own package lock.
func sameDirectory(a, b string) (bool, error) {
	ia, err := dirIdentityOf(a)
	if err != nil {
		return false, fmt.Errorf("gen: identify %s: %w", a, err)
	}
	ib, err := dirIdentityOf(b)
	if err != nil {
		return false, fmt.Errorf("gen: identify %s: %w", b, err)
	}
	return ia == ib, nil
}

// dirIdentityOf is dirIdentity (a seam for tests).
var dirIdentityOf = dirIdentity

// acquireGenLock locks the package directory itself: it opens dir read-only and
// takes the flock(2) on that descriptor. A lock is on the open file, so its
// identity is the inode: a case variant of the path, a symlink, a bind mount
// and any HOME all exclude each other, and a second gen is refused whatever
// spelling or environment it came with. It also takes the identity-keyed cache
// file first (see below). Both descriptors are handed to the child like a lock
// file's. Where the file system cannot lock a directory (dirLockUnsupported),
// the cache file alone serves, which does not exclude runs under different
// HOMEs. A refusal names the absolute path.
func acquireGenLock(dir string) (*heldLock, error) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	f, err := osOpenFile(dir, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.IsDir() {
		f.Close()
		if err == nil {
			err = errors.New("not a directory")
		}
		return nil, fmt.Errorf("gen: lock %s: %w", dir, err)
	}
	// The cache file first, then the directory, in that order in every run, so
	// two runs cannot wait on each other. Taking the cache file always (not only
	// when the directory flock fails) closes the split where a TRANSIENT failure
	// (ENOLCK: lock records exhausted, an NFSv3 lockd timeout) sends one run to
	// the cache file while another holds the directory: that run is excluded by
	// the cache file the other holds as well.
	cache, cerr := acquireCacheFile(dir)
	if cerr != nil && !errors.Is(cerr, errCacheUnusable) {
		f.Close()
		return nil, cerr // a holder, or an I/O error on the lock file
	}
	l, err := lockWith(f, dir, dirLockFile)
	switch {
	case err == nil && cache == nil:
		return l, nil // no usable cache: the directory flock alone
	case err == nil:
		l.also = cache.f
		return l, nil
	case cache != nil && dirLockUnsupported(err):
		return cache, nil // this file system cannot lock a directory
	case cache != nil:
		cache.Release()
		return nil, err
	case dirLockUnsupported(err):
		return nil, cerr // nothing can lock here: say why the cache is unusable
	}
	return nil, err
}
