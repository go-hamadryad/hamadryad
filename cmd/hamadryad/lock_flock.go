//go:build unix && !solaris && !illumos && !aix

package main

import (
	"errors"
	"os"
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
