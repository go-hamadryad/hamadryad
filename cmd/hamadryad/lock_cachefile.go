//go:build windows || solaris || illumos || aix

package main

// usesCacheFile reports whether acquireGenLock keeps a lock file in the user
// cache directory (true here: there is no exclusive lock on a directory
// descriptor on this platform).
const usesCacheFile = true

// acquireGenLock takes the lock file lockPath names, keyed by the directory's
// identity. Runs under different HOMEs (so different cache directories) are not
// excluded on this platform, and stale lock files are never cleaned up.
func acquireGenLock(dir string) (*heldLock, error) {
	p, err := lockPath(dir)
	if err != nil {
		return nil, err
	}
	return lockDir(p)
}
