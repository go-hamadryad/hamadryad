//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperTree is not a test: re-executed by TestRunCommandCancelKillsTheTree
// it is the child (it starts a grandchild and records its pid) or the
// grandchild (it sleeps).
func TestHelperTree(t *testing.T) {
	switch os.Getenv("HAMADRYAD_HELPER") {
	case "child":
		g := exec.Command(os.Args[0], "-test.run=^TestHelperTree$")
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

func TestRunCommandCancelKillsTheTree(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("HAMADRYAD_HELPER", "child")
	t.Setenv("HAMADRYAD_PIDFILE", pidfile)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runCommand(ctx, os.Args[0], t.TempDir(), nil, nil, "-test.run=^TestHelperTree$")
	}()
	var pid int
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(pidfile); err == nil {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the grandchild never started")
		}
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("the grandchild is not running before the cancel: %v", err)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("a cancelled command must fail")
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the grandchild %d outlived the cancelled command: %v", pid, err)
		}
	}
}
