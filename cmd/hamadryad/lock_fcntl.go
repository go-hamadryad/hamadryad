//go:build solaris || illumos || aix

package main

import (
	"errors"
	"os"
	"syscall"
)

// lockFile takes an exclusive, non-blocking POSIX record lock (fcntl F_SETLK)
// on the whole of f: these systems have no syscall.Flock. The lock belongs to
// the process, not to the open file description: a child does not inherit it,
// so a gen killed outright frees it while an update it started still runs, and
// a second lockDir in the same process is not refused. errLocked reports a
// holder in another process.
func lockFile(f *os.File) error {
	lk := syscall.Flock_t{Type: syscall.F_WRLCK, Whence: 0, Start: 0, Len: 0}
	for {
		err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &lk)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EAGAIN), errors.Is(err, syscall.EACCES):
			return errLocked
		}
		return err
	}
}

// unlockFile has nothing to do: closing the descriptor releases the lock.
func unlockFile(*os.File) error { return nil }
