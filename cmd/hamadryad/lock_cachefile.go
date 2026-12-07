//go:build windows || solaris || illumos || aix

package main

// usesCacheFile reports whether acquireGenLock keeps a lock file in the user
// cache directory (true here: there is no exclusive lock on a directory
// descriptor on this platform).
const usesCacheFile = true

// acquireGenLock takes the cache lock file (see acquireCacheLock).
func acquireGenLock(dir string) (*heldLock, error) { return acquireCacheLock(dir) }
