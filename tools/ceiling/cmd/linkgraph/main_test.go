package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-hamadryad/hamadryad/tools/ceiling/internal/linkgraph"
)

func execute(args ...string) (string, error) {
	var out bytes.Buffer
	c := RootCmd()
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(io.Discard)
	err := c.Execute()
	return out.String(), err
}

func write(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCommands(t *testing.T) {
	dump := write(t, "_ -> a\na -> b <ReflectMethod>\n")
	for _, tc := range []struct {
		args []string
		want string // "" means an error is expected
	}{
		{[]string{"deps", "reflect", dump}, "1 ReflectMethod symbol(s)\nb\n  _\n  -> a\n  -> b\n"},
		{[]string{"deps", "chain", dump, "b"}, "_\n-> a\n-> b\n"},
		{[]string{"deps", "chain", dump, "zz"}, ""},
		{[]string{"deps", "reflect", write(t, "not a dump\n")}, ""},
		{[]string{"init", "report", write(t, "init x @1 ms, 0 ms clock, 8 bytes, 1 allocs\n")}, "total 1 packages 8 bytes 1 allocs\n"},
		{[]string{"init", "report", write(t, "nothing\n")}, ""},
		{[]string{"size", "diff", dump, dump}, ""},
		{[]string{"size", "table", dump}, ""},
		{[]string{"variants", "build"}, ""},
	} {
		got, err := execute(tc.args...)
		if (err != nil) != (tc.want == "") {
			t.Errorf("%q: err %v", tc.args, err)
		}
		if !strings.HasSuffix(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestSizeOfItself(t *testing.T) {
	old := goBuild
	defer func() { goBuild = old }()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := old(".", ".", bin, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"size", "diff", bin, bin}, {"size", "table", bin}} {
		got, err := execute(args...)
		if err != nil || !strings.Contains(got, "total") {
			t.Errorf("%q: %v\n%s", args, err, got)
		}
	}
}

// elfBinary is a linux/amd64 binary, built once: what the stub writes.
var elfBinary = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "linkgraph")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "bin")
	if err := realBuild(".", ".", bin, io.Discard); err != nil {
		return nil, err
	}
	return os.ReadFile(bin)
})

// realBuild is goBuild before any test replaces it.
var realBuild = goBuild

// stubBuild replaces goBuild: it writes an ELF binary for every target but
// fail, for which it reports an error, and nothing for skip.
func stubBuild(t *testing.T, fail, skip string) {
	t.Helper()
	elf, err := elfBinary()
	if err != nil {
		t.Fatal(err)
	}
	old := goBuild
	t.Cleanup(func() { goBuild = old })
	goBuild = func(_, _, out string, _ io.Writer) error {
		switch filepath.Base(out) {
		case fail:
			return errBoom
		case skip:
			return nil
		}
		return os.WriteFile(out, elf, 0o755)
	}
}

var errBoom = errors.New("boom")

// fakeRepo is a tree linkgraph.Generate accepts, and the variants a build of it
// makes: offload copies this module only, so the real repository may be absent.
func fakeRepo(t *testing.T) string {
	t.Helper()
	old := variants
	t.Cleanup(func() { variants = old })
	variants = func() []linkgraph.Variant { return []linkgraph.Variant{{Name: "ham"}, {Name: "all3"}} }
	root := t.TempDir()
	for _, f := range []string{
		"cobra/a.go", "pflag/a.go", "internal/a.go",
		"tools/ceiling/fwimg/ham/a.go", "tools/ceiling/stamp/ham/a.go", "tools/ceiling/internal/spec/a.go",
		"go.mod", "tools/ceiling/go.mod", "tools/ceiling/go.sum",
	} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBuild(t *testing.T) {
	stubBuild(t, "", "")
	got, err := execute("variants", "build", "--repo", fakeRepo(t), "--out", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bare", "fwimg-up", "stamp-min", "fwimg-ham", "stamp-all3"} {
		if !strings.Contains(got, name+" ") {
			t.Errorf("%s not built:\n%s", name, got)
		}
	}
	if strings.Contains(got, "loaded         0\n") {
		t.Errorf("a binary with nothing loaded:\n%s", got)
	}
}

// TestBuildUnreadableBinary: a binary whose sizes cannot be read is an error,
// never a size of zero.
func TestBuildUnreadableBinary(t *testing.T) {
	old := goBuild
	defer func() { goBuild = old }()
	goBuild = func(_, _, out string, _ io.Writer) error {
		return os.WriteFile(out, []byte("bin"), 0o755)
	}
	got, err := execute("variants", "build", "--repo", fakeRepo(t), "--out", t.TempDir())
	if err == nil || !strings.HasPrefix(err.Error(), "sizes of bare: ") || got != "" {
		t.Errorf("not an ELF binary: %v\n%s", err, got)
	}
}

func TestBuildStops(t *testing.T) {
	repoRoot := fakeRepo(t)
	for _, name := range []string{"bare", "stamp-min", "fwimg-ham"} {
		stubBuild(t, name, "")
		got, err := execute("variants", "build", "--repo", repoRoot, "--out", t.TempDir())
		if !errors.Is(err, errBoom) || !strings.HasPrefix(err.Error(), "build "+name+": ") {
			t.Errorf("failing %s: %v", name, err)
		}
		if strings.Contains(got, "stamp-all3") {
			t.Errorf("failing %s: the build went on\n%s", name, got)
		}
	}
	stubBuild(t, "", "bare")
	// The missing file is what is reported, not a failure to read its sizes.
	if got, err := execute("variants", "build", "--repo", repoRoot, "--out", t.TempDir()); !errors.Is(err, fs.ErrNotExist) || strings.HasPrefix(err.Error(), "sizes of ") || got != "" {
		t.Errorf("no binary written: %v\n%s", err, got)
	}
	stubBuild(t, "", "")
	if _, err := execute("variants", "build", "--repo", t.TempDir(), "--out", t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("not a repository: %v", err)
	}
	blocked := t.TempDir()
	if err := os.Mkdir(filepath.Join(blocked, "bare.dumpdep"), 0o755); err != nil {
		t.Fatal(err)
	}
	var pe *fs.PathError
	if got, err := execute("variants", "build", "--repo", repoRoot, "--out", blocked); !errors.As(err, &pe) || pe.Op != "open" || got != "" {
		t.Errorf("dump cannot be created: %v\n%s", err, got)
	}
	if _, err := execute("variants", "build", "--repo", repoRoot, "--out", write(t, "x")+"/sub"); !errors.As(err, &pe) || pe.Op != "mkdir" {
		t.Errorf("out under a file: %v", err)
	}
	// Refused before the build starts, not by its first write.
	kept := variants
	variants = func() []linkgraph.Variant {
		t.Error("the build started under a file")
		return nil
	}
	if _, err := execute("variants", "build", "--repo", repoRoot, "--out", write(t, "x")+"/sub"); err == nil {
		t.Error("out under a file: no error")
	}
	variants = kept
	if _, err := execute("variants", "build", "--repo", repoRoot); err == nil || !strings.Contains(err.Error(), "--out") {
		t.Errorf("no --out: %v", err)
	}
}

// TestBuildWithoutWorkingDirectory is the only way filepath.Abs fails.
func TestBuildWithoutWorkingDirectory(t *testing.T) {
	stubBuild(t, "", "")
	root := fakeRepo(t)
	out := t.TempDir()
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Skip(err)
	}
	if _, err := os.Getwd(); err == nil {
		t.Skip("this system still names a removed working directory")
	}
	for _, args := range [][]string{{"--repo", ".", "--out", out}, {"--repo", root, "--out", "rel"}} {
		if _, err := execute(append([]string{"variants", "build"}, args...)...); err == nil || !strings.Contains(err.Error(), "getwd") {
			t.Errorf("%q: %v, want the getwd error", args, err)
		}
	}
}

func sizes(pkgs map[string]uint64) linkgraph.Sizes {
	return linkgraph.Sizes{Packages: pkgs, Sections: map[string]uint64{".text": 7, ".data": 3}, Unsymbolled: map[string]uint64{}}
}

func TestPrintDiff(t *testing.T) {
	var b bytes.Buffer
	printDiff(&b, sizes(map[string]uint64{"a": 10, "b": 5, "same": 4}), sizes(map[string]uint64{"a": 30, "c": 20, "d": 1, "same": 4}))
	want := "== section (total +0)\n== package (total +36)\n      +20 a\n      +20 c\n       +1 d\n       -5 b\n== unsymbolled (total +0)\n"
	if b.String() != want {
		t.Errorf("%q", b.String())
	}
}

func TestPrintTable(t *testing.T) {
	rows := func(min uint64, all ...linkgraph.Sizes) []string {
		var b bytes.Buffer
		printTable(&b, []string{"d/x"}, all, min)
		var names []string
		for _, l := range strings.Split(b.String(), "\n") {
			if f := strings.Fields(l); len(f) > 1 && !strings.HasPrefix(l, "#") && f[0] != "section" && f[0] != "loaded" {
				names = append(names, f[0])
			}
		}
		return names
	}
	x := sizes(map[string]uint64{"small": 1, "same": 50, "up": 90, "z": 20, "y": 20, "aa": 15})
	y := sizes(map[string]uint64{"small": 2, "same": 50, "up": 10, "z": 10, "y": 10, "aa": 10})
	if got := rows(10, x, y); !slices.Equal(got, []string{"up", "y", "z", "aa"}) {
		t.Errorf("two binaries: %q", got)
	}
	if got := rows(30, x); !slices.Equal(got, []string{"same", "up"}) {
		t.Errorf("one binary: %q", got)
	}
	var b bytes.Buffer
	printTable(&b, []string{"d/x"}, []linkgraph.Sizes{x}, 1000)
	for _, want := range []string{"# x\n", "section .text " + strings.Repeat(" ", 37) + "7\n", "loaded total" + strings.Repeat(" ", 38) + "10\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in\n%s", want, b.String())
		}
	}
}

func TestCommandErrors(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := goBuild(".", ".", bin, io.Discard); err != nil {
		t.Fatal(err)
	}
	absent := filepath.Join(t.TempDir(), "absent")
	dir := t.TempDir()
	long := write(t, strings.Repeat("x", 1<<22))
	for _, args := range [][]string{
		{"size", "table", bin, absent}, {"size", "diff", absent, bin}, {"size", "diff", bin, absent},
		{"deps", "reflect", absent}, {"deps", "chain", absent, "a"}, {"init", "report", absent},
		{"deps", "reflect", dir}, {"init", "report", dir}, {"deps", "reflect", long}, {"init", "report", long},
	} {
		got, err := execute(args...)
		if err == nil || got != "" {
			t.Errorf("%q: %v\n%s", args, err, got)
		}
	}
	for _, args := range [][]string{{"deps", "reflect", absent}, {"deps", "chain", absent, "a"}, {"init", "report", absent}} {
		if _, err := execute(args...); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %v", args, err)
		}
	}
	for _, args := range [][]string{{"deps", "reflect", dir}, {"init", "report", dir}} {
		if _, err := execute(args...); err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestMainExits(t *testing.T) {
	oldArgs, oldExit := os.Args, osExit
	defer func() { os.Args, osExit = oldArgs, oldExit }()
	for args, want := range map[string]int{"help": 0, "nonsense": 1} {
		code := 0
		os.Args, osExit = []string{"linkgraph", args}, func(c int) { code = c }
		main()
		if code != want {
			t.Errorf("%s: exit %d, want %d", args, code, want)
		}
	}
}
