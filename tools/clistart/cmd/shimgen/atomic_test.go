package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckOut(t *testing.T) {
	src := fakeTree(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(src, link); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	for name, out := range map[string]string{
		"the source itself":         src,
		"the source, as a symlink":  link,
		"the source, unclean":       filepath.Join(src, "cobra", ".."),
		"a parent of the source":    filepath.Dir(src),
		"the cobra tree":            filepath.Join(src, "cobra"),
		"below the pflag tree":      filepath.Join(src, "pflag", "goflag", "new"),
		"below the cobra tree, via": filepath.Join(link, "cobra", "doc"),
	} {
		if err := checkOut(src, out); err == nil || !strings.Contains(err.Error(), "--out") {
			t.Errorf("%s: err = %v, want a refusal", name, err)
		}
	}
	for name, out := range map[string]string{
		"dropin below the source":    filepath.Join(src, "dropin"),
		"a sibling that is not made": filepath.Join(filepath.Dir(src), "elsewhere", "out"),
		"the sibling of a tree":      filepath.Join(src, "cobra-out"),
	} {
		if err := checkOut(src, out); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// On a case-insensitive file system (macOS, Windows) src/SRC, src/COBRA and
// src/Pflag name the sources: the spelling differs, the file is the same.
func TestCheckOutRefusesACaseChangedSpelling(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	write(t, filepath.Join(src, "cobra", "c.go"), "package cobra\n")
	write(t, filepath.Join(src, "pflag", "p.go"), "package pflag\n")
	if _, err := os.Stat(filepath.Join(base, "SRC")); err != nil {
		t.Skip("case-sensitive file system: src and SRC are two directories")
	}
	for name, out := range map[string]string{
		"SRC":          filepath.Join(base, "SRC"),
		"src/COBRA/x":  filepath.Join(src, "COBRA", "x"),
		"src/Pflag":    filepath.Join(src, "Pflag"),
		"SRC/cobra/x":  filepath.Join(base, "SRC", "cobra", "x", "y"),
		"parent, BASE": filepath.Join(filepath.Dir(src), "..", filepath.Base(filepath.Dir(src))),
	} {
		if err := checkOut(src, out); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}
	if err := checkOut(filepath.Join(base, "SRC"), filepath.Join(src, "dropin")); err != nil {
		t.Errorf("dropin below a case-changed --src: %v", err)
	}
	// The command refuses before it writes anything.
	cmd := RootCmd()
	cmd.SetArgs([]string{"--src", src, "--out", filepath.Join(base, "SRC")})
	if err := cmd.Execute(); err == nil {
		t.Error("the command accepted --out SRC")
	}
	if _, err := os.Stat(filepath.Join(src, "cobra", "c.go")); err != nil {
		t.Errorf("the sources were touched: %v", err)
	}
}

func TestRootCmdRefusesOutOverSrcAndPrintsNothing(t *testing.T) {
	src := fakeTree(t)
	before, err := os.ReadFile(filepath.Join(src, "pflag", "p.go"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := RootCmd()
	var so bytes.Buffer
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", src, "--out", src})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "is, or contains, --src") {
		t.Fatalf("err = %v", err)
	}
	if so.Len() != 0 {
		t.Errorf("the command printed %q: the error is printed once, by main", so.String())
	}
	after, err := os.ReadFile(filepath.Join(src, "pflag", "p.go"))
	if err != nil || !bytes.Equal(before, after) {
		t.Errorf("the sources changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "cobra", "go.mod")); err == nil {
		t.Error("a go.mod was written into the source tree")
	}
}

func TestGenerateAtomicFailureLeavesOutAsItWas(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	write(t, filepath.Join(out, "cobra", "keep.txt"), "old")
	if _, err := generateAtomic(t.TempDir(), out, "1.24"); err == nil {
		t.Fatal("an empty source must fail")
	}
	if b, err := os.ReadFile(filepath.Join(out, "cobra", "keep.txt")); err != nil || string(b) != "old" {
		t.Errorf("out changed: %q %v", b, err)
	}
	ents, err := os.ReadDir(parent)
	if err != nil || len(ents) != 1 {
		t.Errorf("the parent holds %v (%v): a temporary directory was left", ents, err)
	}
}

func TestGenerateAtomicReplacesModulesAndKeepsGoSum(t *testing.T) {
	src := fakeTree(t)
	out := filepath.Join(t.TempDir(), "deep", "out") // neither exists
	if _, err := generateAtomic(src, out, "1.24"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "cobra", "go.sum"), "sum")
	write(t, filepath.Join(out, "cobra", "stale.go"), "package cobra")
	write(t, filepath.Join(out, "other", "x"), "x")
	wrote, err := generateAtomic(src, out, "1.24")
	if err != nil || len(wrote) != 3 {
		t.Fatalf("%v %v", wrote, err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "cobra", "go.sum")); err != nil || string(b) != "sum" {
		t.Errorf("go.sum = %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(out, "cobra", "stale.go")); err == nil {
		t.Error("a file of the earlier run is still there")
	}
	if _, err := os.Stat(filepath.Join(out, "other", "x")); err != nil {
		t.Error("a directory that is not ours was removed")
	}
}

func TestGenerateAtomicErrors(t *testing.T) {
	src := fakeTree(t)
	file := filepath.Join(t.TempDir(), "f")
	write(t, file, "x")
	if _, err := generateAtomic(src, filepath.Join(file, "sub", "out"), "1.24"); err == nil || !strings.Contains(err.Error(), "parent of --out") {
		t.Errorf("a parent below a file: err = %v", err)
	}
	if _, err := generateAtomic(src, file, "1.24"); err == nil || !strings.Contains(err.Error(), "making --out") {
		t.Errorf("an output that is a file: err = %v", err)
	}
	ro := t.TempDir()
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(ro, 0o700)
	if f, err := os.CreateTemp(ro, "probe"); err == nil {
		f.Close()
		t.Skip("directory permissions are not enforced here")
	}
	if _, err := generateAtomic(src, filepath.Join(ro, "out"), "1.24"); err == nil || !strings.Contains(err.Error(), "temporary directory") {
		t.Errorf("an unwritable parent: err = %v", err)
	}
	old := rename
	rename = func(string, string) error { return errors.New("no") }
	defer func() { rename = old }()
	if _, err := generateAtomic(src, filepath.Join(t.TempDir(), "out"), "1.24"); err == nil {
		t.Error("a failed rename must fail")
	}
}
