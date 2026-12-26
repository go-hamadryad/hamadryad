package linkgraph

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestReflectMethodControls is the positive control of the dumpdep reading: a
// method looked up by a name only known at run time must be reported, a
// constant one must not. Without it, "0 ReflectMethod" proves nothing.
func TestReflectMethodControls(t *testing.T) {
	for name, tc := range map[string]struct {
		arg  string
		want bool
	}{"dynamic": {"os.Args[0]", true}, "constant": {`"M"`, false}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := "package main\n\nimport (\n\t\"os\"\n\t\"reflect\"\n)\n\ntype T struct{}\n\nfunc (T) M() {}\n\nfunc main() {\n\tif len(os.Args) > 9 {\n\t\treflect.ValueOf(T{}).MethodByName(" + tc.arg + ")\n\t}\n}\n"
			for f, s := range map[string]string{"main.go": src, "go.mod": "module control\n\ngo 1.27\n"} {
				if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			c := exec.Command("go", "build", "-ldflags=-dumpdep", "-o", filepath.Join(dir, "bin"), ".")
			c.Dir = dir
			c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
			out, err := c.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			d, err := ReadDeps(strings.NewReader(string(out)))
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(d.ReflectMethod, "main.main"); got != tc.want {
				t.Fatalf("main.main ReflectMethod = %v, want %v (all: %q)", got, tc.want, d.ReflectMethod)
			}
		})
	}
}

func TestReadDeps(t *testing.T) {
	d, err := ReadDeps(strings.NewReader("noise\n_ -> a\na -> type:func() (x) <UsedInIface>\ntype:func() (x) <UsedInIface> -> b <ReflectMethod>\nb -> a\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.ReflectMethod, []string{"b"}) {
		t.Fatalf("ReflectMethod %q", d.ReflectMethod)
	}
	want := []string{"_", "a", "type:func() (x)", "b"}
	if got := d.Chain("b"); !slices.Equal(got, want) {
		t.Fatalf("chain %q, want %q", got, want)
	}
}

func TestPackageOf(t *testing.T) {
	for sym, want := range map[string]string{
		"net/url.escape": "net/url", "main.main": "main", "type:.eq.x": "type:", `go:string."a.b"`: "go:",
		"slices.SortFunc[go.shape.string]": "slices", "github.com/a/b.(*T).M": "github.com/a/b", "plain": "(other)",
	} {
		if got := PackageOf(sym); got != want {
			t.Errorf("PackageOf(%q) = %q, want %q", sym, got, want)
		}
	}
}

func TestSizesOf(t *testing.T) {
	secs := []*elf.Section{
		{},
		{SectionHeader: elf.SectionHeader{Name: ".text", Flags: elf.SHF_ALLOC, Size: 100}},
		{SectionHeader: elf.SectionHeader{Name: ".debug_info", Size: 500}},
	}
	s := sizesOf(secs, []elf.Symbol{
		{Name: "a.f", Section: 1, Size: 30}, {Name: "a.g", Section: 1, Size: 10},
		{Name: "a.dwarf", Section: 2, Size: 9}, {Name: "undefined", Section: elf.SHN_UNDEF, Size: 9},
		{Name: "abs", Section: elf.SHN_ABS, Size: 9},
	})
	if len(s.Sections) != 1 || s.Packages["a"] != 40 || len(s.Packages) != 1 || s.Unsymbolled[".text"] != 60 {
		t.Fatalf("%+v", s)
	}
}

func TestReadInit(t *testing.T) {
	in, err := ReadInit(strings.NewReader("init internal/bytealg @0.008 ms, 0 ms clock, 0 bytes, 0 allocs\nout\ninit net @1.2 ms, 0.02 ms clock, 896 bytes, 9 allocs\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 2 || in[1] != (Init{"net", 896, 9}) {
		t.Fatalf("%+v", in)
	}
}

// TestDropImport checks that the declarations depending on a dropped one go
// too, that a same-named field or method elsewhere does not, and that imports
// left unused are removed.
func TestDropImport(t *testing.T) {
	dir := t.TempDir()
	src := `package p

import (
	"fmt"
	"net"
	"strings"
)

type ip net.IP

func (i ip) String() string { return fmt.Sprint(net.IP(i)) }

func New() *ip { return new(ip) }

func Use() *ip { return New() }

type other struct{ ip int }

func (o other) New() int { return o.ip }

func Keep(s string) string { return strings.ToUpper(s) }
`
	file := filepath.Join(dir, "a.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := DropImport(dir, "net"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, gone := range []string{`"net"`, `"fmt"`, "type ip", "func New()", "func Use"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q is still there:\n%s", gone, got)
		}
	}
	for _, kept := range []string{`"strings"`, "type other", "func (o other) New()", "func Keep"} {
		if !strings.Contains(got, kept) {
			t.Errorf("%q is gone:\n%s", kept, got)
		}
	}
}

func TestReplaceRefuses(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("aa"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"b", "a"} {
		if err := replace(file, old, "c"); err == nil {
			t.Errorf("replace %q: no error", old)
		}
	}
}
