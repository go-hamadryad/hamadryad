package linkgraph

import (
	"debug/elf"
	"errors"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tree writes the files of a fixture, a path ending in "/" being a directory.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		dir := filepath.Dir(p)
		if strings.HasSuffix(name, "/") {
			dir = p
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, "/") {
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func fakeRepo() map[string]string {
	return map[string]string{
		"cobra/a.go": "package cobra\n", "pflag/a.go": "package pflag\n", "internal/a.go": "package internal\n",
		"tools/ceiling/fwimg/ham/a.go": "package main\n", "tools/ceiling/stamp/ham/a.go": "package main\n",
		"tools/ceiling/internal/spec/a.go": "package spec\n",
		"go.mod":                           "module r\n", "tools/ceiling/go.mod": "module c\n", "tools/ceiling/go.sum": "sum\n",
	}
}

// unprivileged skips a test that needs file permissions to be enforced.
func unprivileged(t *testing.T) {
	t.Helper()
	if os.Getuid() <= 0 {
		t.Skip("permissions are not enforced")
	}
}

// TestCopyGoUnreadable holds copyGo's walk-error guard by an assertion, and so
// runs before TestGenerate, whose missing directory would only panic without it.
func TestCopyGoUnreadable(t *testing.T) {
	unprivileged(t)
	from := tree(t, map[string]string{"closed/a.go": "a"})
	closed := filepath.Join(from, "closed")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(closed, 0o755)
	if err := copyGo(from, t.TempDir()); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("%v", err)
	}
}

func TestGenerate(t *testing.T) {
	out := t.TempDir()
	dir, err := Generate(tree(t, fakeRepo()), out, Variant{Name: "ham"})
	if err != nil || dir != filepath.Join(out, "tools/ceiling") {
		t.Fatalf("%q, %v", dir, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || string(b) != "module c\n\nreplace github.com/go-hamadryad/hamadryad => ../..\n" {
		t.Fatalf("%q, %v", b, err)
	}
	for _, missing := range []string{"cobra/a.go", "tools/ceiling/go.sum"} {
		files := fakeRepo()
		delete(files, missing)
		if _, err := Generate(tree(t, files), t.TempDir(), Variant{}); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("without %s: %v", missing, err)
		}
	}
	boom := errors.New("boom")
	oldRead, oldWrite := readFile, writeFile
	defer func() { readFile, writeFile = oldRead, oldWrite }()
	readFile = func(string) ([]byte, error) { return nil, boom }
	if _, err := Generate(tree(t, fakeRepo()), t.TempDir(), Variant{}); !errors.Is(err, boom) {
		t.Errorf("go.mod unread: %v", err)
	}
	readFile, writeFile = oldRead, func(string, []byte, fs.FileMode) error { return boom }
	if _, err := Generate(tree(t, fakeRepo()), t.TempDir(), Variant{}); !errors.Is(err, boom) {
		t.Errorf("go.mod unwritten: %v", err)
	}
	writeFile = oldWrite
	_, err = Generate(tree(t, fakeRepo()), t.TempDir(), Variant{Name: "v", Edits: []func(string) error{func(string) error { return boom }}})
	if !errors.Is(err, boom) || !strings.HasPrefix(err.Error(), "variant v: ") {
		t.Errorf("failing edit: %v", err)
	}
}

func TestCopyGo(t *testing.T) {
	from := tree(t, map[string]string{
		"go.mod": "module m\n", "a.go": "a", "a_test.go": "t", "notes.txt": "n",
		"sub/b.go": "b", "nested/go.mod": "module n\n", "nested/c.go": "c",
	})
	to := t.TempDir()
	if err := copyGo(from, to); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"a.go": true, "sub/b.go": true, "a_test.go": false, "notes.txt": false, "go.mod": false, "nested/c.go": false} {
		if _, err := os.Stat(filepath.Join(to, name)); (err == nil) != want {
			t.Errorf("%s copied = %v, want %v", name, err == nil, want)
		}
	}
}

func TestCopyFileRefuses(t *testing.T) {
	root := tree(t, map[string]string{"f": "x"})
	to := filepath.Join(root, "out")
	if err := copyFile(filepath.Join(root, "absent"), to); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent source: %v", err)
	}
	if _, err := os.Stat(to); err == nil {
		t.Error("a destination was written for an absent source")
	}
	var pe *fs.PathError
	if err := copyFile(filepath.Join(root, "f"), filepath.Join(root, "f/sub/g")); !errors.As(err, &pe) || pe.Op != "mkdir" {
		t.Errorf("parent is a file: %v", err)
	}
}

func TestReplaceErrors(t *testing.T) {
	root := tree(t, map[string]string{"f": "ab"})
	if err := replace(filepath.Join(root, "absent"), "a", "c"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("absent file: %v", err)
	}
	if err := replaceAll(filepath.Join(root, "f"), [2]string{"z", "y"}, [2]string{"a", "c"}); err == nil {
		t.Error("a pair that matches nothing was passed over")
	}
}

// TestEditsStopAtTheFirstRefusal gives each multi-step edit a tree in which
// only the first step fails: the later ones succeeding must not hide it.
func TestEditsStopAtTheFirstRefusal(t *testing.T) {
	csv := tree(t, map[string]string{
		"pflag/slice.go": "package pflag\n",
		"pflag/string_to.go": "\t\"encoding/csv\"\n\t\"io\"\n" +
			"\t\tr := csv.NewReader(strings.NewReader(val))\n\t\tvar err error\n\t\tss, err = r.Read()\n\t\tif err != nil {\n\t\t\treturn err\n\t\t}\n" +
			"\t\tif _, err := r.Read(); err != io.EOF { //nolint:errorlint // same comparison as upstream\n" +
			"\t\t\treturn fmt.Errorf(\"must be a single CSV record; quote fields containing newlines\")\n\t\t}\n",
	})
	if err := dropCSV(csv); err == nil {
		t.Error("dropCSV: slice.go has nothing to edit, yet no error")
	}
	if err := dropNet(tree(t, map[string]string{"pflag/usage.go": "package pflag\n"})); err == nil {
		t.Error("dropNet: usage.go has nothing to edit, yet no error")
	}
}

func TestDropImportRefuses(t *testing.T) {
	const uses = "package p\n\nimport \"net\"\n\nvar IP net.IP\n\nvar Kept int\n"
	if err := DropImport("[", "net"); !errors.Is(err, filepath.ErrBadPattern) {
		t.Errorf("bad pattern: %v", err)
	}
	if err := DropImport(tree(t, map[string]string{"a.go": "package p\n\nfunc {\n"}), "net"); err == nil {
		t.Error("unparsable file: no error")
	}

	old := formatNode
	defer func() { formatNode = old }()
	boom := errors.New("boom")
	formatNode = func(io.Writer, *token.FileSet, any) error { return boom }
	dir := tree(t, map[string]string{"a.go": uses})
	if err := DropImport(dir, "net"); !errors.Is(err, boom) {
		t.Errorf("failing printer: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "a.go")); err != nil || string(b) != uses {
		t.Errorf("the file was rewritten after a failed print: %q, %v", b, err)
	}
}

func TestDropImportReadOnly(t *testing.T) {
	unprivileged(t)
	dir := tree(t, map[string]string{"a.go": "package p\n\nimport \"net\"\n\nvar IP net.IP\n\nvar Kept int\n"})
	if err := os.Chmod(filepath.Join(dir, "a.go"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := DropImport(dir, "net"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("%v", err)
	}
}

func TestReadSizesRefuses(t *testing.T) {
	read := func(path string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("ReadSizes(%s) panicked: %v", path, r)
			}
		}()
		_, err = ReadSizes(path)
		return err
	}
	dir := tree(t, map[string]string{"main.go": "package main\n\nfunc main() {}\n", "go.mod": "module s\n\ngo 1.27\n"})
	var fe *elf.FormatError
	if err := read(filepath.Join(dir, "main.go")); !errors.As(err, &fe) {
		t.Errorf("not an ELF file: %v", err)
	}
	c := exec.Command("go", "build", "-ldflags=-s", "-o", "bin", ".")
	c.Dir = dir
	c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := read(filepath.Join(dir, "bin")); !errors.Is(err, elf.ErrNoSymbols) {
		t.Errorf("stripped binary: %v", err)
	}
}

func TestReadInitRefuses(t *testing.T) {
	for _, line := range []string{
		"init x @1 ms, 0 ms clock, -1 bytes, 1 allocs\n",
		"init x @1 ms, 0 ms clock, 8 bytes, many allocs\n",
	} {
		if got, err := ReadInit(strings.NewReader(line)); err == nil || got != nil {
			t.Errorf("%q: %v, %v", line, got, err)
		}
	}
}

func TestCutFlags(t *testing.T) {
	for in, want := range map[string]bool{
		"a": false, "a <UsedInIface>": false, "a <ReflectMethod>": true,
		"a <UsedInIface> <ReflectMethod>": true, "a <ReflectMethod> <UsedInIface>": true,
	} {
		if name, rm := cutFlags(in); name != "a" || rm != want {
			t.Errorf("cutFlags(%q) = %q, %v", in, name, rm)
		}
	}
	if name, rm := cutFlags("a <UsedInIface> <UsedInIface> <UsedInIface>"); name != "" || rm {
		t.Errorf("three flags: %q, %v", name, rm)
	}
}
