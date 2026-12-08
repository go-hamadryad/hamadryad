//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperWinTree is not a test: re-executed by TestCancelEndsTheJob it is the
// child (it starts a grandchild and records its pid) or the grandchild (it
// sleeps).
func TestHelperWinTree(t *testing.T) {
	switch os.Getenv("HAMADRYAD_HELPER") {
	case "child":
		g := exec.Command(os.Args[0], "-test.run=^TestHelperWinTree$")
		g.Env = append(os.Environ(), "HAMADRYAD_HELPER=grandchild")
		if err := g.Start(); err != nil {
			os.Exit(2)
		}
		tmp := os.Getenv("HAMADRYAD_PIDFILE") + ".tmp"
		os.WriteFile(tmp, []byte(strconv.Itoa(g.Process.Pid)), 0o644)
		os.Rename(tmp, os.Getenv("HAMADRYAD_PIDFILE"))
		g.Wait()
	case "grandchild":
		time.Sleep(time.Minute)
	}
}

// A cancelled context ends the grandchild too: it is in the child's Job Object.
func TestCancelEndsTheJob(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HAMADRYAD_HELPER", "child")
	t.Setenv("HAMADRYAD_PIDFILE", pidfile)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runCommand(ctx, os.Args[0], t.TempDir(), nil, nil, "-test.run=^TestHelperWinTree$")
	}()
	var pid int
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(pidfile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the grandchild never started")
		}
	}
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatalf("the grandchild is not running before the cancel: %v", err)
	}
	defer syscall.CloseHandle(h)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a cancelled command must fail")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("runCommand did not return after the cancel")
	}
	if ev, err := syscall.WaitForSingleObject(h, 10000); err != nil || ev != syscall.WAIT_OBJECT_0 {
		t.Fatalf("the grandchild %d outlived the cancel: event %d, %v", pid, ev, err)
	}
}

// A clean finish leaves a process the command started running: the job's
// kill-on-close is cleared before its handle is closed.
func TestReleaseDoesNotKillSurvivors(t *testing.T) {
	c := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestHelperWinTree$")
	c.Env = append(os.Environ(), "HAMADRYAD_HELPER=grandchild")
	adopt, release := ownGroup(c)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	adopt()
	release()
	time.Sleep(300 * time.Millisecond)
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(c.Process.Pid))
	if err != nil {
		t.Fatalf("the process is gone after release: %v", err)
	}
	defer syscall.CloseHandle(h)
	if ev, _ := syscall.WaitForSingleObject(h, 0); ev != syscall.WAIT_TIMEOUT {
		t.Fatalf("release ended the process: event %d", ev)
	}
}
