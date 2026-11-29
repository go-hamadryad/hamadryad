package main

import (
	"errors"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The injected file must be valid Go and carry the arguments it was given.
func TestRenderParses(t *testing.T) {
	src := render("--input x -d")
	if _, err := parser.ParseFile(token.NewFileSet(), "b_test.go", src, 0); err != nil {
		t.Fatalf("injected source does not parse: %v", err)
	}
	if !strings.Contains(src, `[]string{"--input", "x", "-d"}`) {
		t.Fatalf("arguments not rendered:\n%s", src)
	}
}

// runCLI runs the command line; a panic is a failed assertion, not luck.
func runCLI(t *testing.T, r runner, args ...string) error {
	t.Helper()
	c := RootCmd(r)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("panicked on %v: %v", args, p)
		}
	}()
	return c.Execute()
}

func TestRefusals(t *testing.T) {
	d := t.TempDir()
	file := filepath.Join(d, "afile")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(d, "w2")
	if err := os.MkdirAll(filepath.Join(srcDir, "clistart_bench_src.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	ovDir := filepath.Join(d, "w3")
	if err := os.MkdirAll(filepath.Join(ovDir, "overlay.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	never := func(string, []string) error { t.Error("runner called after a refusal"); return nil }
	for name, args := range map[string][]string{
		"no dir":           {"--work", d},
		"no work":          {"--dir", d},
		"work under file":  {"--dir", d, "--work", filepath.Join(file, "sub")},
		"src is a dir":     {"--dir", d, "--work", srcDir},
		"overlay is a dir": {"--dir", d, "--work", ovDir},
	} {
		if err := runCLI(t, never, args...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The directory creation is the refusal here, not the write after it.
	err := runCLI(t, never, "--dir", d, "--work", filepath.Join(file, "sub"))
	if err == nil || !strings.Contains(err.Error(), "mkdir") {
		t.Errorf("work under a file: %v, want a mkdir error", err)
	}
}

func TestPlanRunsGoTest(t *testing.T) {
	d := t.TempDir()
	var gotDir string
	var gotArgs []string
	r := func(dir string, a []string) error { gotDir, gotArgs = dir, a; return nil }
	if err := runCLI(t, r, "--dir", d, "--work", filepath.Join(d, "w"), "--memprofile", "m.out", "--args", "--help"); err != nil {
		t.Fatal(err)
	}
	if gotDir != d || gotArgs[0] != "test" || gotArgs[len(gotArgs)-1] != "." {
		t.Fatalf("dir %q args %v", gotDir, gotArgs)
	}
	if !slices.Contains(gotArgs, "-memprofile") {
		t.Fatalf("%v lacks -memprofile", gotArgs)
	}
	ov, err := os.ReadFile(filepath.Join(d, "w", "overlay.json"))
	if err != nil || !strings.Contains(string(ov), "zz_clistart_bench_test.go") {
		t.Fatalf("overlay %q, %v", ov, err)
	}
}

func TestRunnerErrorPropagates(t *testing.T) {
	d := t.TempDir()
	boom := errors.New("boom")
	err := runCLI(t, func(string, []string) error { return boom }, "--dir", d, "--work", filepath.Join(d, "w"))
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}
