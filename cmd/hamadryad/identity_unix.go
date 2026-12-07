//go:build unix

package main

import (
	"fmt"
	"os"
	"syscall"
)

// dirIdentity names a directory by device and inode, not by spelling.
func dirIdentity(dir string) (string, error) {
	fi, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	return inodeName(fi, dir)
}

// inodeName is dirIdentity for a stat already made.
func inodeName(fi os.FileInfo, dir string) (string, error) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("gen: no inode for %s", dir)
	}
	return fmt.Sprintf("%x-%x", uint64(st.Dev), uint64(st.Ino)), nil
}
