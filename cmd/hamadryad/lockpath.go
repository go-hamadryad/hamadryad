package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// namedIdentity is dirIdentity with the directory named in a failure: Windows
// returns the bare "The system cannot find the file specified." without it.
func namedIdentity(dir string) (string, error) {
	return nameIdentityFailure(dir)(dirIdentity(dir))
}

// nameIdentityFailure returns the function that adds dir to an identity error
// that does not already name it.
func nameIdentityFailure(dir string) func(string, error) (string, error) {
	return func(id string, err error) (string, error) {
		if err != nil && !strings.Contains(err.Error(), dir) {
			return "", fmt.Errorf("gen: identity of %s: %w", dir, err)
		}
		return id, err
	}
}

// cacheHint names the variables that decide the user cache directory here.
func cacheHint() string {
	switch runtime.GOOS {
	case "darwin", "ios":
		return "HOME"
	case "windows":
		return "LocalAppData"
	case "plan9":
		return "home"
	}
	return "XDG_CACHE_HOME or HOME"
}

// acquireCacheLock takes the lock file lockPath names, keyed by the directory's
// identity. Runs under different HOMEs (so different cache directories) are not
// excluded through it, and stale lock files are never cleaned up. It is the lock
// on Windows, Solaris, illumos and AIX. On the flock platforms acquireGenLock
// takes the same file too (acquireCacheFile), and alone when a file system
// cannot lock a directory.
func acquireCacheLock(dir string) (*heldLock, error) {
	p, err := lockPath(dir)
	if err != nil {
		return nil, err
	}
	return lockDir(p)
}

// errNoCacheDir marks lockPath's failure to resolve a cache directory at all
// (no HOME, a relative path).
var errNoCacheDir = errors.New("no cache directory")

// lockPath returns the lock file of the package directory dir, creating its
// parent. It is the lock where the directory itself cannot be locked (Windows
// and the fcntl platforms), and the first of two on the flock platforms. The file lives in os.UserCacheDir()/hamadryad/genlock
// and is named by the directory's identity (device and inode, or volume and file
// index), not by its spelling: a case variant or a symlink of the path shares
// the lock. The cache root must be absolute, and there is no fallback location:
// two runs choosing different places would both hold "the" lock. Runs under
// different cache directories are therefore not excluded, and a lock file of a
// directory that is gone stays.
func lockPath(dir string) (string, error) { return lockPathWith(dir, lockSuffix) }

// lockPathWith is lockPath with the lock file's suffix given: the package lock
// and the module lock of one directory are two files.
func lockPathWith(dir, suffix string) (string, error) {
	id, err := namedIdentity(dir)
	if err != nil {
		return "", err
	}
	cache, err := os.UserCacheDir()
	if err == nil && !filepath.IsAbs(cache) {
		err = fmt.Errorf("cache directory %q is not absolute", cache)
	}
	if err != nil {
		return "", fmt.Errorf("gen: no place for the lock file: %w (set %s to an absolute path): %w", err, cacheHint(), errNoCacheDir)
	}
	root := filepath.Join(cache, "hamadryad", "genlock")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("gen: create the lock directory %s: %w", root, err)
	}
	return filepath.Join(root, id+suffix), nil
}
