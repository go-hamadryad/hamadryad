//go:build !unix && !windows

package main

import (
	"fmt"
	"path/filepath"
)

// dirIdentity falls back to the real path: nothing locks here anyway.
func dirIdentity(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", []byte(real)), nil
}
