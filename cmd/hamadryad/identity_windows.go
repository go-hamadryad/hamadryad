//go:build windows

package main

import (
	"fmt"
	"syscall"
)

// dirIdentity names a directory by volume serial number and file index, read
// from a handle opened with FILE_FLAG_BACKUP_SEMANTICS (needed for directories).
func dirIdentity(dir string) (string, error) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	var fi syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &fi); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x-%x-%x", fi.VolumeSerialNumber, fi.FileIndexHigh, fi.FileIndexLow), nil
}
