//go:build unix

package main

import (
	"errors"
	"syscall"
)

// dirLockFile is the lock taken on the directory descriptor (a seam for tests;
// only the flock platforms use it, the others always use the cache file).
var dirLockFile = lockFile

// dirLockUnsupported reports an error that means the file system cannot lock a
// directory descriptor, not that someone holds the lock: Linux NFS and CIFS
// emulate flock with fcntl record locks, which fail on an O_RDONLY descriptor
// (EBADF), and NFSv4 cannot lock a directory at all (ENOLCK, ENOTSUP).
func dirLockUnsupported(err error) bool {
	return errors.Is(err, syscall.ENOLCK) || errors.Is(err, syscall.EBADF) ||
		errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP)
}
