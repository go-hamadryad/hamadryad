package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartbenchArgs(t *testing.T) {
	args := startbenchArgs("/d", paths[2], 400, 1, false, "", 8)
	if len(args) != 13 || args[9] != "up=/d/fwimg-up info x" {
		t.Errorf("each command must be ONE argument: %q", args)
	}
	got := strings.Join(args, " ")
	want := "startbench --rounds 400 --copies 3 --baseline up --max-load 8 " +
		"up=/d/fwimg-up info x ham=/d/fwimg-ham info x min=/d/fwimg-min info x bare=/d/bare"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	got = strings.Join(startbenchArgs("/d", paths[3], 10, 3, true, "h", 4.5), " ")
	for _, s := range []string{"--runs 3", "--pmu-sudo", "--host h", "--max-load 4.5", "up=/d/stamp-up --pretool"} {
		if !strings.Contains(got, s) {
			t.Errorf("%q missing from %s", s, got)
		}
	}
}

func TestProgramsCoverEveryPath(t *testing.T) {
	m := programs()
	if len(m) != 7 {
		t.Errorf("want 7 programs, got %d", len(m))
	}
	for _, p := range paths {
		for _, v := range variants {
			if _, ok := m[p.Pilot+"-"+v]; !ok {
				t.Errorf("%s: no program %s-%s", p.Name, p.Pilot, v)
			}
		}
	}
}

// fake replaces the two external commands for one test.
func fake(t *testing.T, b func(out, pkg string, w io.Writer) error, o func(args []string, r io.Writer) error) {
	t.Helper()
	ob, oo := goBuild, offloadRun
	goBuild, offloadRun = b, o
	t.Cleanup(func() { goBuild, offloadRun = ob, oo })
}

func writeFile(out, _ string, _ io.Writer) error { return os.WriteFile(out, []byte("xyz"), 0o755) }

func execute(args ...string) (string, error) {
	c := RootCmd()
	var b bytes.Buffer
	c.SetOut(&b)
	c.SetErr(&b)
	c.SetArgs(append([]string{}, args...)) // never nil: nil would read os.Args
	err := c.Execute()
	return b.String(), err
}

func TestOutRequired(t *testing.T) {
	if _, err := execute(); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Errorf("want a refusal naming --out, got %v", err)
	}
}

func TestBuildOnlyPrintsSizesAndCommands(t *testing.T) {
	fake(t, writeFile, func([]string, io.Writer) error { t.Error("startbench must not run without --run"); return nil })
	out, err := execute("--out", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "SIZE "); n != 7 {
		t.Errorf("want 7 SIZE lines, got %d", n)
	}
	if n := strings.Count(out, "offload [startbench"); n != len(paths) {
		t.Errorf("want %d command lines, got %d", len(paths), n)
	}
	if !strings.Contains(out, "3 bytes") {
		t.Errorf("size of the built file missing: %s", out)
	}
}

func TestRunWritesOneReportPerPath(t *testing.T) {
	dir := t.TempDir()
	fake(t, writeFile, func(_ []string, r io.Writer) error { _, err := io.WriteString(r, "REPORT"); return err })
	if _, err := execute("--out", dir, "--run"); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Join(dir, "report-"+p.Name+".txt"))
		if err != nil || string(b) != "REPORT" {
			t.Errorf("%s: %q, %v", p.Name, b, err)
		}
	}
}

func TestFailuresAreReported(t *testing.T) {
	boom := errors.New("boom")
	t.Run("mkdir", func(t *testing.T) {
		fake(t, func(string, string, io.Writer) error {
			t.Error("must not build when the out directory cannot be made")
			return nil
		}, nil)
		file := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := execute("--out", filepath.Join(file, "sub")); err == nil {
			t.Error("want an error when the out directory cannot be made")
		}
	})
	t.Run("build", func(t *testing.T) {
		fake(t, func(string, string, io.Writer) error { return boom }, nil)
		if _, err := execute("--out", t.TempDir()); !errors.Is(err, boom) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("stat", func(t *testing.T) {
		fake(t, func(string, string, io.Writer) error { return nil }, nil)
		if _, err := execute("--out", t.TempDir()); err == nil {
			t.Error("want an error when the binary is missing")
		}
	})
	t.Run("stat error is returned, not a panic", func(t *testing.T) {
		// The stub returns a USABLE FileInfo together with the error, so that a
		// build without the guard carries on and succeeds: the mutant that
		// deletes the guard fails this assertion instead of panicking.
		fake(t, writeFile, nil)
		real, err := os.Stat(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		old := statFile
		statFile = func(string) (os.FileInfo, error) { return real, boom }
		t.Cleanup(func() { statFile = old })
		var b bytes.Buffer
		if err := build(t.TempDir(), &b); !errors.Is(err, boom) {
			t.Errorf("build must return the stat error, got %v", err)
		}
		if strings.Contains(b.String(), "SIZE") {
			t.Errorf("no size may be printed after a failed stat: %s", b.String())
		}
	})
	t.Run("report", func(t *testing.T) {
		dir := t.TempDir()
		fake(t, writeFile, func([]string, io.Writer) error { t.Error("must not run"); return nil })
		if err := os.Mkdir(filepath.Join(dir, "report-"+paths[0].Name+".txt"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := execute("--out", dir, "--run"); err == nil {
			t.Error("want an error when the report cannot be created")
		}
	})
	t.Run("startbench", func(t *testing.T) {
		fake(t, writeFile, func([]string, io.Writer) error { return boom })
		if _, err := execute("--out", t.TempDir(), "--run"); !errors.Is(err, boom) {
			t.Errorf("got %v", err)
		}
	})
}
