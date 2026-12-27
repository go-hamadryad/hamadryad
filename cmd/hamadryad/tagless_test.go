package main

// The default route end to end, with the real go command and no tags, on the
// CLI of testdata/tagless: what `go build` gives its user after `gen`.

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const optInWarning = "will NOT use the tables"

// taglessModule copies the fixture into a module of its own that builds against
// this repository.
func taglessModule(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join("testdata", "tagless", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod := "module example.com/tool\n\ngo 1.27.4\n\nrequire github.com/go-hamadryad/hamadryad v0.0.0\n\n" +
		"replace github.com/go-hamadryad/hamadryad => " + strconv.Quote(filepath.ToSlash(root)) + "\n"
	writeFixture(t, dir, "go.mod", mod)
	writeFixture(t, dir, "main.go", string(src))
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "off")
	return dir
}

func writeFixture(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// genOutput runs gen on dir and returns what it wrote on stderr.
func genOutput(t *testing.T, dir string) string {
	t.Helper()
	logs := t.TempDir()
	out, err := os.Create(filepath.Join(logs, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	errOut, err := os.Create(filepath.Join(logs, "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errOut.Close()
	gerr := generate(dir, out, errOut)
	o, _ := os.ReadFile(out.Name())
	e, _ := os.ReadFile(errOut.Name())
	if gerr != nil {
		t.Fatalf("gen: %v\n%s%s", gerr, o, e)
	}
	return string(e)
}

// probe builds dir with the go build flags given and runs the binary with the
// fixture's probe on.
func probe(t *testing.T, dir string, flags []string, args ...string) (string, error) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tool.exe")
	build := exec.CommandContext(context.Background(), "go", append(append([]string{"build", "-o", bin}, flags...), ".")...)
	build.Dir = dir
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build %v: %v\n%s", flags, err, b)
	}
	c := exec.Command(bin, args...)
	c.Env = append(os.Environ(), "TAGLESS_PROBE=1")
	b, err := c.CombinedOutput()
	return string(b), err
}

func TestGenTaglessBuildUsesTheTables(t *testing.T) {
	dir := taglessModule(t)
	if e := genOutput(t, dir); strings.Contains(e, optInWarning) {
		t.Fatalf("tables on by default, yet gen warned:\n%s", e)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--help"}, "from the tables: tool\n"},
		{[]string{"run", "--help"}, "from the tables: tool run\n"},
	} {
		if got, err := probe(t, dir, nil, tc.args...); err != nil || got != tc.want {
			t.Errorf("tagless %v ignores the tables: %v\n%s", tc.args, err, got)
		}
	}
	// The control: the probe does tell a build without the tables apart.
	got, err := probe(t, dir, []string{"-tags", "hamadryad_notables"}, "--help")
	if err == nil || !strings.Contains(got, "no tables registered") {
		t.Fatalf("notables build: %v\n%s", err, got)
	}
}

// A CLI whose cobra import is seen only under -tags hamadryad: the tables stay
// opt-in, and gen itself has to say so and why.
func TestGenAnnouncesTheOptInFallback(t *testing.T) {
	dir := taglessModule(t)
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, dir, "main.go", "//go:build hamadryad\n\n"+string(src))
	writeFixture(t, dir, "stub.go", "//go:build !hamadryad\n\npackage main\n\nfunc main() {}\n")

	e := genOutput(t, dir)
	const want = "hamadryad gen: warning: your CLI will NOT use the tables unless it is built with -tags hamadryad: " +
		"zz_hamadryad_prebuilt.go stays opt-in because the route without tags cannot be resolved (gen: . imports neither "
	if !strings.Contains(e, want) {
		t.Fatalf("gen did not announce the fallback:\n%q", e)
	}
	tables, err := os.ReadFile(filepath.Join(dir, "zz_hamadryad_prebuilt.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"\n//go:build hamadryad\n", "\n// Opt-in (-tags hamadryad) because the route without tags cannot be resolved ("} {
		if !strings.Contains(string(tables), s) {
			t.Errorf("tables header lacks %q:\n%s", s, tables)
		}
	}
}
