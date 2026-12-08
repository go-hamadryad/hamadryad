//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// TestCancelErrors drives Cmd.Cancel against a live child with kill(2) faked,
// to pin what each failure of each of the three calls (SIGTERM, the signal-0
// look, SIGKILL) makes Cancel return, and that SIGKILL is not sent when the
// group left on its own.
func TestCancelErrors(t *testing.T) {
	type reply map[syscall.Signal]error
	tests := []struct {
		name     string
		reaped   bool
		reply    reply
		want     error
		wantSigs []syscall.Signal
	}{
		{name: "child already reaped", reaped: true, want: os.ErrProcessDone},
		{name: "SIGTERM refused", reply: reply{syscall.SIGTERM: syscall.EPERM}, want: syscall.EPERM,
			wantSigs: []syscall.Signal{syscall.SIGTERM}},
		{name: "group gone before SIGTERM", reply: reply{syscall.SIGTERM: syscall.ESRCH}, want: os.ErrProcessDone,
			wantSigs: []syscall.Signal{syscall.SIGTERM}},
		{name: "group leaves within the grace", reply: reply{0: syscall.ESRCH}, want: nil,
			wantSigs: []syscall.Signal{syscall.SIGTERM, 0}},
		{name: "SIGKILL finds the group gone", reply: reply{syscall.SIGKILL: syscall.ESRCH}, want: nil,
			wantSigs: []syscall.Signal{syscall.SIGTERM, 0, syscall.SIGKILL}},
		{name: "SIGKILL refused", reply: reply{syscall.SIGKILL: syscall.EPERM}, want: syscall.EPERM,
			wantSigs: []syscall.Signal{syscall.SIGTERM, 0, syscall.SIGKILL}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := exec.CommandContext(context.Background(), "sleep", "30")
			ownGroup(c)
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			if tc.reaped {
				_ = c.Process.Kill()
				_ = c.Wait()
			} else {
				defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
			}
			var got []syscall.Signal
			oldKill, oldGrace := killProc, killGrace
			killProc = func(_ int, sig syscall.Signal) error {
				if len(got) == 0 || got[len(got)-1] != 0 || sig != 0 {
					got = append(got, sig)
				}
				return tc.reply[sig]
			}
			killGrace = 30 * time.Millisecond
			t.Cleanup(func() { killProc, killGrace = oldKill, oldGrace })
			err := c.Cancel()
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("Cancel = %v, want %v", err, tc.want)
			}
			if len(got) != len(tc.wantSigs) {
				t.Fatalf("signals sent %v, want %v", got, tc.wantSigs)
			}
			for i := range got {
				if got[i] != tc.wantSigs[i] {
					t.Fatalf("signals sent %v, want %v", got, tc.wantSigs)
				}
			}
		})
	}
}
