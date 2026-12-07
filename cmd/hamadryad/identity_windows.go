//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var procGetFileInformationByHandleEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetFileInformationByHandleEx")

// fileIDInfoClass is FILE_INFO_BY_HANDLE_CLASS FileIdInfo.
const fileIDInfoClass = 18

// fileIDInfo is FILE_ID_INFO: a 64-bit volume serial and a 128-bit file id.
type fileIDInfo struct {
	VolumeSerialNumber uint64
	FileID             [16]byte
}

// dirIdentity names a directory by volume and file identity, read from a handle
// opened with FILE_FLAG_BACKUP_SEMANTICS (needed for directories). It prefers
// the 128-bit FILE_ID_INFO (GetFileInformationByHandleEx), which is unique on
// ReFS (Dev Drive), where the 64-bit file index of GetFileInformationByHandle is
// not guaranteed to be: there two directories could share one lock file and the
// second gen be refused for nothing (exclusion itself is never lost). Where the
// call is unavailable or refused (older Windows, FAT, some network shares) it
// falls back to the 64-bit index.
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
	var id fileIDInfo
	if procGetFileInformationByHandleEx.Find() == nil {
		r, _, _ := procGetFileInformationByHandleEx.Call(uintptr(h), fileIDInfoClass,
			uintptr(unsafe.Pointer(&id)), unsafe.Sizeof(id))
		if r != 0 {
			return fmt.Sprintf("%x-%x", id.VolumeSerialNumber, id.FileID), nil
		}
	}
	var fi syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &fi); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x-%x-%x", fi.VolumeSerialNumber, fi.FileIndexHigh, fi.FileIndexLow), nil
}
