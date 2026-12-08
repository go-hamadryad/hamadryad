//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

// The Job Object calls are not in package syscall, and the root module has no
// dependency (golang.org/x/sys is not one), so they are bound by hand from
// kernel32 (declared in lock_windows.go). No cgo.
var (
	procCreateJobObject      = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJob    = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob   = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject   = kernel32.NewProc("TerminateJobObject")
	jobObjectExtendedLimit   = uintptr(9)         // JobObjectExtendedLimitInformation
	jobLimitKillOnClose      = uint32(0x00002000) // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	processSetQuotaTerminate = uint32(0x0100 | 0x0001)
)

// jobObject is a Windows Job Object that owns the child and everything it
// starts. A handle to the job, unlike a pid, cannot come to name another
// process, so cancelling it cannot hit a reused pid; and KILL_ON_JOB_CLOSE ends
// the tree if gen itself dies, which the OS turns into a close of the handle.
type jobObject struct {
	mu       sync.Mutex
	h        syscall.Handle // 0 once released
	assigned bool           // the child is in the job
}

// newJob creates a job that kills its processes when its last handle closes.
func newJob() (*jobObject, error) {
	r, _, err := procCreateJobObject.Call(0, 0)
	if r == 0 {
		return nil, err
	}
	j := &jobObject{h: syscall.Handle(r)}
	if err := j.setLimitFlags(jobLimitKillOnClose); err != nil {
		syscall.CloseHandle(j.h)
		return nil, err
	}
	return j, nil
}

// setLimitFlags sets JOBOBJECT_EXTENDED_LIMIT_INFORMATION.BasicLimitInformation.LimitFlags.
// The structure is passed as bytes because its layout differs between 32 and 64
// bits (LARGE_INTEGER fields are 8-aligned in C, not in Go): LimitFlags is at
// offset 16 on both, the whole structure is 144 bytes on 64-bit and 112 on
// 32-bit, and everything else stays zero.
func (j *jobObject) setLimitFlags(flags uint32) error {
	size := 144
	if unsafe.Sizeof(uintptr(0)) == 4 {
		size = 112
	}
	buf := make([]byte, size)
	binary.LittleEndian.PutUint32(buf[16:], flags)
	r, _, err := procSetInformationJob.Call(uintptr(j.h), jobObjectExtendedLimit, uintptr(unsafe.Pointer(&buf[0])), uintptr(size))
	if r == 0 {
		return err
	}
	return nil
}

// assign puts the process with this pid into the job. The caller has not
// waited on it yet, so the pid is still the child's.
func (j *jobObject) assign(pid int) error {
	p, err := syscall.OpenProcess(processSetQuotaTerminate, false, uint32(pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(p)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return os.ErrProcessDone
	}
	r, _, err := procAssignProcessToJob.Call(uintptr(j.h), uintptr(p))
	if r == 0 {
		return err
	}
	j.assigned = true
	return nil
}

// terminate ends every process in the job. It reports false when the job holds
// nothing to end (the child not assigned yet, assignment failed, or released),
// so the caller falls back to killing the child itself.
func (j *jobObject) terminate() (bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 || !j.assigned {
		return false, nil
	}
	r, _, err := procTerminateJobObject.Call(uintptr(j.h), 1)
	if r == 0 {
		return true, err
	}
	return true, nil
}

// release closes the handle once the command is over. KILL_ON_JOB_CLOSE is
// cleared first: a process the update left running on purpose (a background
// job that holds the output open, which gen warns about) is not to be killed
// by a clean finish, as it is not on Unix.
func (j *jobObject) release() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return
	}
	j.setLimitFlags(0)
	syscall.CloseHandle(j.h)
	j.h = 0
}

// ownGroup makes a cancelled context end the child's whole process tree with a
// Job Object: adopt (called after Start) assigns the child to a job created
// here, Cancel terminates the job, release closes it. Windows has no signal to
// ask a console child to stop first, so the termination is immediate.
//
// Residual window, not closed: the child runs between Start and adopt, and a
// descendant it started in that window is outside the job (os/exec cannot
// create the process suspended). If the job cannot be created or joined, Cancel
// falls back to killing the child alone, as exec.CommandContext would.
func ownGroup(c *exec.Cmd) (adopt, release func()) {
	job, err := newJob()
	if err != nil {
		job = nil
	}
	c.Cancel = func() error {
		if job != nil {
			if ok, err := job.terminate(); ok {
				return err
			}
		}
		return c.Process.Kill()
	}
	adopt = func() {
		if job != nil {
			if err := job.assign(c.Process.Pid); err != nil {
				job.release() // Cancel then falls back to killing the child
			}
		}
	}
	release = func() {
		if job != nil {
			job.release()
		}
	}
	return adopt, release
}

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles on Windows, so gen alone holds the lock.
func holdLock(*exec.Cmd, []*os.File) {}
