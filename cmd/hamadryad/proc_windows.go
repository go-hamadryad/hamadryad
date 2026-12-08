//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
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

// setLimitFlags sets JOBOBJECT_EXTENDED_LIMIT_INFORMATION.BasicLimitInformation.LimitFlags,
// the structure being built by jobExtendedLimitInfo (portable, layout tested).
func (j *jobObject) setLimitFlags(flags uint32) error {
	buf := jobExtendedLimitInfo(flags, int(unsafe.Sizeof(uintptr(0))))
	r, _, err := procSetInformationJob.Call(uintptr(j.h), jobObjectExtendedLimit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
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
// so the caller falls back to taskkill /T.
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
// by a clean finish, as it is not on Unix. It returns the error of clearing the
// flag: the handle is closed all the same, and the caller says that the
// survivors die with it.
func (j *jobObject) release() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.h == 0 {
		return nil
	}
	err := j.setLimitFlags(0)
	syscall.CloseHandle(j.h)
	j.h = 0
	return err
}

// warnOut receives the warnings below; a variable so tests can read them.
var warnOut io.Writer = os.Stderr

func warnf(format string, args ...any) {
	fmt.Fprintf(warnOut, "hamadryad: warning: "+format+"\n", args...)
}

// taskkillTree ends the tree rooted at pid with `taskkill /T /F /PID`, the
// fallback when no Job Object holds the child; if taskkill itself fails the
// child alone is killed, as exec.CommandContext would.
func taskkillTree(c *exec.Cmd) error {
	if err := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run(); err != nil {
		return c.Process.Kill()
	}
	return nil
}

// ownGroup makes a cancelled context end the child's whole process tree with a
// Job Object: adopt (called after Start) assigns the child to a job created
// here, Cancel terminates the job, release closes it. Windows has no signal to
// ask a console child to stop first, so the termination is immediate.
//
// Residual window, not closed: the child runs between Start and adopt, and a
// descendant it started in that window is outside the job (os/exec cannot
// create the process suspended). If the job cannot be created, configured or
// joined, one warning on stderr names the failing call, and Cancel falls back
// to `taskkill /T /F /PID` (what gen used before the job), not to killing the
// child alone.
func ownGroup(c *exec.Cmd) (adopt, release func()) {
	job, err := newJob()
	if err != nil {
		warnf("no Job Object for the update's processes (%v); a cancel will use taskkill /T instead", err)
		job = nil
	}
	c.Cancel = func() error {
		if job != nil {
			if ok, err := job.terminate(); ok {
				return err
			}
		}
		return taskkillTree(c)
	}
	adopt = func() {
		if job != nil {
			if err := job.assign(c.Process.Pid); err != nil {
				warnf("AssignProcessToJobObject: %v; a cancel will use taskkill /T instead", err)
				job.release() // empty job: nothing to lose; Cancel then uses taskkill
			}
		}
	}
	release = func() {
		if job != nil {
			if err := job.release(); err != nil {
				warnf("SetInformationJobObject (clearing KILL_ON_JOB_CLOSE): %v; processes the update left running will be killed when the job handle closes", err)
			}
		}
	}
	return adopt, release
}

// holdLock cannot hand the lock file to the child here: os/exec has no
// ExtraFiles on Windows, so gen alone holds the lock.
func holdLock(*exec.Cmd, []*os.File) {}
