//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// killGrace is how long a cancelled update's process group has, after SIGTERM,
// to exit on its own before it is sent SIGKILL. A variable so tests can shorten it.
var killGrace = 5 * time.Second

// killPoll is how often the group is looked at during the grace period.
const killPoll = 10 * time.Millisecond

// killProc is kill(2); a variable so tests can fake the errors a real group
// cannot be made to return.
var killProc = syscall.Kill

// ownGroup puts the child in a process group of its own and makes a cancelled
// context end the whole group: `go test` runs the compiled test binary as a
// grandchild, which exec.CommandContext's default kill (the child only) leaves
// running. Signalling the negative pid reaches every member (kill(2)).
//
// The group first gets SIGTERM, so that `go run`, `go test` and what they run
// can clean up (temporary directories, build locks); SIGKILL follows if a
// member is still alive after killGrace. exec.Cmd.Cancel is the hook: os/exec
// (go1.27.4, exec.go watchCtx and Wait) runs it on its own goroutine, but Wait
// receives the watcher's result (exec.go:952) only after Cancel has returned,
// and the WaitDelay timer starts only then (exec.go:837). So the caller waits
// for Cancel: after a cancel, a tree that ignores SIGTERM ends about killGrace
// (5 s) later, up to about killGrace+pipeGrace (7 s) when a survivor also holds
// the output pipes; a tree that obeys SIGTERM ends at once, since the poll
// returns as soon as the group is empty. The group
// is looked at with signal 0 to the negative pid, which succeeds while any
// member (a zombie included, until Wait reaps it) remains, so a grandchild that
// ignores SIGTERM still gets its SIGKILL after the child is gone.
//
// Nothing is sent once the child has been waited on and the group is empty:
// the pid could then name an unrelated process or group. Signal 0 on the
// os.Process answers os.ErrProcessDone from the first reap on; that state is
// kept by os.Process under its own lock, so unlike a read of c.ProcessState
// (which Wait writes while Cancel runs) the check is race-free. A window
// remains between a look at the group and the kill: the pid is reserved as a
// process group id while any member lives, so only a group that emptied within
// killPoll of the look, and whose id was then reused for another group, could
// be hit.
func ownGroup(c *exec.Cmd) (adopt, release func()) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if err := c.Process.Signal(syscall.Signal(0)); err != nil {
			return os.ErrProcessDone
		}
		pgid := -c.Process.Pid
		if err := killProc(pgid, syscall.SIGTERM); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
		for deadline := time.Now().Add(killGrace); time.Now().Before(deadline); time.Sleep(killPoll) {
			if err := killProc(pgid, 0); errors.Is(err, syscall.ESRCH) {
				return nil // the whole group left within the grace period
			}
		}
		if err := killProc(pgid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err
		}
		return nil
	}
	return func() {}, func() {}
}

// holdLock gives the child the lock files as its descriptors 3 (and 4 where gen
// holds two). The lock is on the open file description, so it is held until the
// last process that has the descriptor (the child and what it started, which
// keep it across exec) exits, even if gen is killed first.
func holdLock(c *exec.Cmd, fs []*os.File) { c.ExtraFiles = fs }
