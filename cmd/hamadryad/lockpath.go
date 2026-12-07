package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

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
// on Windows, Solaris, illumos and AIX, and the fallback elsewhere when a file
// system cannot lock a directory.
func acquireCacheLock(dir string) (*heldLock, error) {
	p, err := lockPath(dir)
	if err != nil {
		return nil, err
	}
	return lockDir(p)
}

// errCacheUnusable marks acquireCacheFile's failure to get at a cache lock file
// at all (no cache directory, not writable): not a holder, and not a reason to
// stop where the directory flock works.
var errCacheUnusable = errors.New("cache lock unusable")

// acquireCacheFile is acquireCacheLock for the flock platforms, which also lock
// the directory: a cache that cannot be reached is reported as errCacheUnusable
// (wrapping the cause), while a holder or a failing lock call is returned as is.
func acquireCacheFile(dir string) (*heldLock, error) {
	p, err := lockPath(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCacheUnusable, err)
	}
	f, err := osOpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCacheUnusable, err)
	}
	// A refusal names the package directory, which the other run locks as well.
	return lockWith(f, dir, lockFile)
}

// lockPath returns the lock file of the package directory dir, creating its
// parent. It is used where the directory itself cannot be locked (Windows and
// the fcntl platforms). The file lives in os.UserCacheDir()/hamadryad/genlock
// and is named by the directory's identity (device and inode, or volume and file
// index), not by its spelling: a case variant or a symlink of the path shares
// the lock. The cache root must be absolute, and there is no fallback location:
// two runs choosing different places would both hold "the" lock. Runs under
// different cache directories are therefore not excluded, and a lock file of a
// directory that is gone stays.
func lockPath(dir string) (string, error) {
	id, err := dirIdentity(dir)
	if err != nil {
		return "", err
	}
	cache, err := os.UserCacheDir()
	if err == nil && !filepath.IsAbs(cache) {
		err = fmt.Errorf("cache directory %q is not absolute", cache)
	}
	if err != nil {
		return "", fmt.Errorf("gen: no place for the lock file: %w (set %s to an absolute path)", err, cacheHint())
	}
	root := filepath.Join(cache, "hamadryad", "genlock")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("gen: create the lock directory %s: %w", root, err)
	}
	return filepath.Join(root, id+lockSuffix), nil
}
