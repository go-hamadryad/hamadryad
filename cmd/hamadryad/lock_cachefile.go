//go:build windows || solaris || illumos || aix

package main

// usesCacheFile reports whether acquireGenLock keeps a lock file in the user
// cache directory (true here: there is no exclusive lock on a directory
// descriptor on this platform).
const usesCacheFile = true

// acquireGenLock takes the cache lock file (see acquireCacheLock).
func acquireGenLock(dir string) (*heldLock, error) { return acquireCacheLock(dir) }

// tryModLock is one attempt at the module lock: the module's cache file, like
// the package lock (no directory lock exists here, so an unusable cache is an
// error, as it is for the package lock). A holder is errLocked.
func tryModLock(_, modRoot string) (*heldLock, error) { return moduleCacheFile(modRoot) }
