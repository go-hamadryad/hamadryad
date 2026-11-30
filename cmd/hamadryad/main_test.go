package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dirWithMain(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "main.go"), []byte("// c\npackage tool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGenWritesTheTestAndRunsGoTestWithUpdate(t *testing.T) {
	d := dirWithMain(t)
	var gotDir string
	var gotArgs []string
	old := runGo
	runGo = func(dir string, _, _ *os.File, args ...string) error { gotDir, gotArgs = dir, args; return nil }
	defer func() { runGo = old }()

	root := RootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"gen", d})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if gotDir != d || !strings.Contains(strings.Join(gotArgs, " "), "-tags hamadryad") || !strings.HasSuffix(strings.Join(gotArgs, " "), "-args -hamadryad.update") {
		t.Fatalf("%q %v", gotDir, gotArgs)
	}
	b, err := os.ReadFile(filepath.Join(d, "zz_hamadryad_prebuilt_test.go"))
	if err != nil || !strings.Contains(string(b), "package tool") || !strings.Contains(string(b), "gen.Check(t") {
		t.Fatalf("%v\n%s", err, b)
	}
}

func TestGenReportsFailures(t *testing.T) {
	old := runGo
	defer func() { runGo = old }()
	runGo = func(string, *os.File, *os.File, ...string) error { return errors.New("boom") }
	if err := generate(dirWithMain(t), nil, nil); err == nil || err.Error() != "boom" {
		t.Fatalf("%v", err)
	}
	if err := generate(t.TempDir(), nil, nil); err == nil || !strings.Contains(err.Error(), "no Go package") {
		t.Fatalf("a dir with no package: %v", err)
	}
	if err := generate(filepath.Join(t.TempDir(), "nope"), nil, nil); err == nil || strings.Contains(err.Error(), "zz_hamadryad") {
		t.Fatalf("a missing dir must fail at the read: %v", err)
	}
}

func TestGenCannotWriteTheTestFile(t *testing.T) {
	d := dirWithMain(t)
	// A directory where the generated test belongs: writing it fails, and go
	// test must not run.
	if err := os.Mkdir(filepath.Join(d, "zz_hamadryad_prebuilt_test.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	ran := false
	old := runGo
	runGo = func(string, *os.File, *os.File, ...string) error { ran = true; return nil }
	defer func() { runGo = old }()
	if err := generate(d, nil, nil); err == nil || ran {
		t.Fatalf("err %v, ran %v", err, ran)
	}
}

func TestMainExitsOnError(t *testing.T) {
	code := -1
	oldExit, oldArgs := osExit, os.Args
	osExit = func(c int) { code = c }
	os.Args = []string{"hamadryad", "nosuch"}
	defer func() { osExit, os.Args = oldExit, oldArgs }()
	main()
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
}
