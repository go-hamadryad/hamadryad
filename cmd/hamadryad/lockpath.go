package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// absPath is filepath.Abs; a seam so a test can force its failure.
var absPath = filepath.Abs

// lockPath returns the lock file of the package directory dir, creating its
// parent. The file lives in os.UserCacheDir()/hamadryad/genlock, named by the
// hex sha256 of the directory's absolute path with symlinks resolved, so it
// never lands in the package (git add -A cannot commit it), the same directory
// reached through a symlink shares one lock, and the directory's name cannot
// inject into the path. There is deliberately no fallback location: two runs
// choosing different places would both hold "the" lock.
func lockPath(dir string) (string, error) {
	abs, err := absPath(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("gen: no place for the lock file: %w (set HOME or XDG_CACHE_HOME; LocalAppData on Windows)", err)
	}
	root := filepath.Join(cache, "hamadryad", "genlock")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("gen: create the lock directory %s: %w", root, err)
	}
	sum := sha256.Sum256([]byte(real))
	return filepath.Join(root, hex.EncodeToString(sum[:])+lockSuffix), nil
}
