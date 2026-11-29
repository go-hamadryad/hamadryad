//go:build windows

package cobra

import (
	"syscall"
	"unsafe"
)

// startedByExplorer reports whether the process was started by double-clicking
// the executable in Windows Explorer: its parent process is explorer.exe.
// It replaces github.com/inconshreveable/mousetrap so that this module keeps
// zero third-party dependencies; it uses only the standard syscall package.
func startedByExplorer() bool {
	pe, err := processEntry(syscall.Getpid())
	if err != nil {
		return false
	}
	parent, err := processEntry(int(pe.ParentProcessID))
	if err != nil {
		return false
	}
	name := syscall.UTF16ToString(parent.ExeFile[:])
	return name == "explorer.exe"
}

func processEntry(pid int) (*syscall.ProcessEntry32, error) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(snapshot)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snapshot, &entry); err != nil {
		return nil, err
	}
	for {
		if entry.ProcessID == uint32(pid) {
			return &entry, nil
		}
		if err := syscall.Process32Next(snapshot, &entry); err != nil {
			return nil, err
		}
	}
}
