package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteImports(t *testing.T) {
	src := `package x

import (
	"fmt"
	flag "github.com/go-hamadryad/hamadryad/pflag" // keep this comment
	"github.com/go-hamadryad/hamadryad/cobra"
	"github.com/other/thing"
)

var _ = fmt.Sprint
`
	got, err := rewriteImports([]byte(src), rewrites())
	if err != nil {
		t.Fatal(err)
	}
	want := `package x

import (
	"fmt"
	flag "github.com/spf13/pflag" // keep this comment
	"github.com/spf13/cobra"
	"github.com/other/thing"
)

var _ = fmt.Sprint
`
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRewriteImportsLeavesOthersAlone(t *testing.T) {
	src := "package x\n\nimport \"github.com/go-hamadryad/hamadryad/pflag/extra\"\nimport \"strings\"\n\nvar _ = strings.ToUpper\n"
	got, err := rewriteImports([]byte(src), rewrites())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("a path that only starts like ours was rewritten:\n%s", got)
	}
}

func TestRewriteImportsErrorsOnBadSource(t *testing.T) {
	if _, err := rewriteImports([]byte("not go at all"), rewrites()); err == nil {
		t.Fatal("want a parse error")
	}
}

func TestRewriteImportsDoesNotAliasItsInput(t *testing.T) {
	src := []byte("package x\n\nimport \"github.com/go-hamadryad/hamadryad/pflag\"\n")
	keep := string(src)
	if _, err := rewriteImports(src, rewrites()); err != nil {
		t.Fatal(err)
	}
	if string(src) != keep {
		t.Fatal("the input was modified")
	}
}

func TestWanted(t *testing.T) {
	for name, want := range map[string]bool{
		"command.go":      true,
		"command_test.go": false,
		"LICENSE":         true,
		"LICENSE.txt":     true,
		"NOTICE":          true,
		"NOTICES":         false,
		"README.md":       false,
		"testdata":        false,
	} {
		if got := wanted(name); got != want {
			t.Errorf("wanted(%q) = %v, want %v", name, got, want)
		}
	}
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCopyPackageEmptyIsAnError(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "only_test.go"), "package x\n")
	if err := copyPackage(src, filepath.Join(t.TempDir(), "d"), rewrites()); err == nil {
		t.Fatal("a directory with no Go source must be refused")
	}
	if err := copyPackage(filepath.Join(src, "missing"), t.TempDir(), rewrites()); err == nil {
		t.Fatal("a missing directory must be refused")
	}
}

func TestCopyPackageBadSourceNamesTheFile(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "bad.go"), "not go")
	err := copyPackage(src, filepath.Join(t.TempDir(), "d"), rewrites())
	if err == nil || !strings.Contains(err.Error(), "bad.go") {
		t.Fatalf("err = %v, want it to name bad.go", err)
	}
}

func fakeTree(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	write(t, filepath.Join(src, "pflag", "p.go"), "package pflag\n\nconst P = 1\n")
	write(t, filepath.Join(src, "pflag", "p_test.go"), "package pflag\n")
	write(t, filepath.Join(src, "pflag", "LICENSE"), "lic\n")
	write(t, filepath.Join(src, "pflag", "testdata", "x"), "skip\n")
	write(t, filepath.Join(src, "cobra", "c.go"), "package cobra\n\nimport \"github.com/go-hamadryad/hamadryad/pflag\"\n\nconst C = pflag.P\n")
	return src
}

func TestGenerate(t *testing.T) {
	src, out := fakeTree(t), filepath.Join(t.TempDir(), "o")
	if err := generate(src, out, "1.24"); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join(out, p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("cobra/go.mod"); got != "module github.com/spf13/cobra\n\ngo 1.24\n" {
		t.Errorf("cobra go.mod = %q", got)
	}
	if got := read("pflag/go.mod"); got != "module github.com/spf13/pflag\n\ngo 1.24\n" {
		t.Errorf("pflag go.mod = %q", got)
	}
	if got := read("cobra/c.go"); !strings.Contains(got, `"github.com/spf13/pflag"`) || strings.Contains(got, "go-hamadryad") {
		t.Errorf("cobra/c.go not rewritten:\n%s", got)
	}
	if read("pflag/LICENSE") != "lic\n" {
		t.Error("licence not copied")
	}
	for _, gone := range []string{"pflag/p_test.go", "pflag/testdata"} {
		if _, err := os.Stat(filepath.Join(out, gone)); err == nil {
			t.Errorf("%s must not be copied", gone)
		}
	}
}

func TestGenerateFailsOnMissingSource(t *testing.T) {
	if err := generate(t.TempDir(), t.TempDir(), "1.24"); err == nil {
		t.Fatal("a source with no pflag/ cobra/ must be refused")
	}
}

// The shim of the REAL packages must build as the upstream paths: a consumer
// that imports github.com/spf13/cobra and is pointed at the shims by replace
// compiles. This is the property the whole harness stands on.
func TestRealShimBuildsAsUpstreamPaths(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cobra", "command.go")); err != nil {
		t.Skipf("not inside a hamadryad checkout: %v", err)
	}
	out := t.TempDir()
	if err := generate(root, filepath.Join(out, "shim"), "1.24"); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(out, "app")
	write(t, filepath.Join(app, "go.mod"), "module example.com/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgithub.com/spf13/pflag v1.1.0\n)\n\nreplace github.com/spf13/cobra => "+filepath.Join(out, "shim", "cobra")+"\n\nreplace github.com/spf13/pflag => "+filepath.Join(out, "shim", "pflag")+"\n")
	write(t, filepath.Join(app, "main.go"), "package main\n\nimport (\n\t\"github.com/spf13/cobra\"\n\t\"github.com/spf13/pflag\"\n)\n\nfunc main() {\n\tvar fs *pflag.FlagSet\n\t_ = fs\n\t_ = (&cobra.Command{Use: \"x\"}).Execute()\n}\n")
	cmd := exec.Command("go", "build", "-o", filepath.Join(out, "app.bin"), ".")
	cmd.Dir = app
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local")
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err := cmd.Run(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, b.String())
	}
}

func TestRootCmd(t *testing.T) {
	src, out := fakeTree(t), filepath.Join(t.TempDir(), "o")
	cmd := RootCmd()
	var so bytes.Buffer
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", src, "--out", out})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(so.String(), "wrote "+out+"/pflag and "+out+"/cobra") {
		t.Errorf("output %q", so.String())
	}
	if _, err := os.Stat(filepath.Join(out, "cobra", "go.mod")); err != nil {
		t.Error(err)
	}

	cmd = RootCmd()
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", src})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "--out is required") {
		t.Errorf("err = %v", err)
	}
	cmd = RootCmd()
	cmd.SetOut(&so)
	cmd.SetErr(&so)
	cmd.SetArgs([]string{"--src", t.TempDir(), "--out", t.TempDir()})
	if err := cmd.Execute(); err == nil {
		t.Error("a bad source must fail")
	}
}

func TestMainExits(t *testing.T) {
	var code int
	old := osExit
	osExit = func(c int) { code = c }
	defer func() { osExit = old }()
	oldArgs := os.Args
	os.Args = []string{"shimgen", "--bogus"}
	defer func() { os.Args = oldArgs }()
	main()
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
}
