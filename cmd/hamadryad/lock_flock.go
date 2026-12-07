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

// usesCacheFile reports whether acquireGenLock always keeps a lock file in the
// user cache directory (false here: the package directory is locked itself,
// except on a file system that cannot, see dirLockUnsupported).
const usesCacheFile = false

// dirLockFile is the lock taken on the directory descriptor (a seam for tests).
var dirLockFile = lockFile

// dirLockUnsupported reports an error that means the file system cannot lock a
// directory descriptor, not that someone holds the lock: Linux NFS and CIFS
// emulate flock with fcntl record locks, which fail on an O_RDONLY descriptor
// (EBADF), and NFSv4 cannot lock a directory at all (ENOLCK, ENOTSUP).
func dirLockUnsupported(err error) bool {
	return errors.Is(err, syscall.ENOLCK) || errors.Is(err, syscall.EBADF) ||
		errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP)
}

// acquireGenLock locks the package directory itself: it opens dir read-only and
// takes the flock(2) on that descriptor, with no lock file anywhere. A lock is
// on the open file, so its identity is the inode: a case variant of the path, a
// symlink, a bind mount and any HOME all exclude each other, and a second gen
// is refused whatever spelling or environment it came with. The descriptor is
// handed to the child like a lock file's. Where the file system cannot lock a
// directory (dirLockUnsupported), it falls back to the identity-keyed cache file,
// which does not exclude runs under different HOMEs. A refusal names the
// absolute path.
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
	l, err := lockWith(f, dir, dirLockFile)
	if err != nil && dirLockUnsupported(err) {
		return acquireCacheLock(dir)
	}
	return l, err
}
