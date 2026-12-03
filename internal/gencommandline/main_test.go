package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (up, ours string) {
	t.Helper()
	up, ours = t.TempDir(), t.TempDir()
	write(t, up, "a.go", `package pflag

import (
	"time"
	goflag "flag"
)

// Duration doc.
func Duration(name string, value time.Duration, usage string) *time.Duration {
	return CommandLine.DurationP(name, "", value, usage)
}

// Own is declared by us already.
func Own() { CommandLine.x() }

// NoCL calls another package-level function.
func NoCL() { Duration("a", 0, "") }

// Unexported is skipped.
func unexported() { CommandLine.x() }

// G uses an aliased import.
func G(f *goflag.Flag) { CommandLine.AddGoFlag(f) }

// Method is not a package-level function.
func (f *FlagSet) Method() { CommandLine.x() }
`)
	write(t, up, "a_test.go", "package pflag\nfunc TestX() { CommandLine.x() }\n")
	write(t, ours, "o.go", "package pflag\nfunc Own() {}\n")
	write(t, ours, "gen.go", "package pflag\nfunc Duration() {}\n")
	return up, ours
}

func TestGenerateCopiesOnlyForwardersWeLack(t *testing.T) {
	up, ours := fixture(t)
	got, err := generate(up, ours, "gen.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		"Code generated", "// Duration doc.", "func Duration(name string, value time.Duration",
		"return CommandLine.DurationP(name, \"\", value, usage)", "// G uses an aliased import.",
		"\"time\"", "goflag \"flag\"",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in\n%s", want, s)
		}
	}
	if !strings.Contains(s, "func NoCL() { Duration(") {
		t.Errorf("non-forwarder not copied:\n%s", s)
	}
	for _, bad := range []string{"Own", "unexported", "Method", "TestX"} {
		if strings.Contains(s, bad) {
			t.Errorf("unexpected %q in\n%s", bad, s)
		}
	}
	if strings.Count(s, "// Duration doc.") != 1 {
		t.Errorf("doc comment duplicated:\n%s", s)
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	up, ours := fixture(t)
	a, _ := generate(up, ours, "gen.go")
	b, _ := generate(up, ours, "gen.go")
	if !bytes.Equal(a, b) {
		t.Fatal("two runs differ")
	}
}

func TestGenerateErrors(t *testing.T) {
	up, ours := fixture(t)
	if _, err := generate(filepath.Join(up, "missing"), ours, "gen.go"); err == nil {
		t.Error("missing upstream dir: want error")
	}
	if _, err := generate(up, filepath.Join(ours, "missing"), "gen.go"); err == nil {
		t.Error("missing our dir: want error")
	}
	write(t, up, "bad.go", "package pflag\nfunc (")
	if _, err := generate(up, ours, "gen.go"); err == nil {
		t.Error("syntax error: want error")
	}
}

func TestRun(t *testing.T) {
	up, ours := fixture(t)
	out := filepath.Join(t.TempDir(), "out.go")
	var so, se bytes.Buffer
	if c := run([]string{"-upstream", up, "-ours", ours, "-out", out}, &so, &se); c != 0 {
		t.Fatalf("exit %d: %s", c, se.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	if c := run([]string{"-upstream", up}, &so, &se); c != 2 {
		t.Errorf("missing flags: exit %d, want 2", c)
	}
	// All three required flags are present, so only the parse error can give 2.
	if c := run([]string{"-upstream", up, "-ours", ours, "-out", out, "-bogus"}, &so, &se); c != 2 {
		t.Errorf("bad flag: exit %d, want 2", c)
	}
	if c := run([]string{"-upstream", filepath.Join(up, "nope"), "-ours", ours, "-out", out}, &so, &se); c != 1 {
		t.Errorf("bad dir: exit %d, want 1", c)
	}
	if c := run([]string{"-upstream", up, "-ours", ours, "-out", filepath.Join(out, "x", "y.go")}, &so, &se); c != 1 {
		t.Errorf("unwritable: exit %d, want 1", c)
	}
}

func TestMainUsesOsExit(t *testing.T) {
	var code = -1
	osExit = func(c int) { code = c }
	defer func() { osExit = os.Exit }()
	old := os.Args
	os.Args = []string{"x", "-bogus"}
	defer func() { os.Args = old }()
	main()
	if code != 2 {
		t.Fatalf("code %d", code)
	}
}
