package ceiling

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var cases = map[string][][]string{
	"fwimg": {
		{"--version"}, {"--help"}, {"-h"}, {"help"}, {"info", "x"}, {"info", "x", "--json"},
		{"-o", "f", "info", "x"}, {"verify", "--manifest", "m", "img"}, {"verify", "--manifest=m", "--require-hash", "img"},
		{"info"}, {"info", "x", "y"}, {"verify"}, {}, {"x"}, {"x", "y"}, {"-o", "f", "x"}, {"-ovf"}, {"-Oihex", "x"},
		{"--help=maybe"}, {"--verilog-data-width=q", "--zz"}, {"--gap-warn=-1"}, {"-o", "f", "-z"},
		{"--zz"}, {"-z"}, {"--output"}, {"-o"}, {"--gap-warn", "x"}, {"--uimage-os", "300"},
		{"--verilog-data-width", "q", "x"}, {"info", "--zz", "x"}, {"info", "-I", "elf", "x"},
		{"--fit-add", "a", "--fit-add=b", "x"}, {"--", "--version"}, {"--version", "--no-verify"},
	},
	"stamp": {
		{"--pretool"}, {"--hook"}, {"--help"}, {"-h"}, {"why"}, {"why", "--last", "3"}, {"why", "x"},
		{"--tolerance", "5m", "--pretool"}, {"--max-blocks=4", "--transcript", "t", "--hook"},
		{"x", "--pretool"}, {"--zz"}, {"-z"}, {"--tolerance", "x"}, {"--transcript"}, {"why", "--zz"},
		{"why", "--last", "x"}, {"--clock"}, {"--pretool=1"},
		{"--"}, {"--", "--pretool"}, {"--", "why"}, {"--pretool=maybe"}, {"--zz", "why"}, {"--pretool", "--"},
	},
}

type result struct {
	out, err string
	code     int
}

func run(t *testing.T, bin string, args []string) result {
	t.Helper()
	var o, e bytes.Buffer
	c := exec.Command(bin, args...)
	c.Stdout, c.Stderr = &o, &e
	err := c.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return result{o.String(), e.String(), code}
}

func build(t *testing.T, dir, pkg, name string) string {
	t.Helper()
	bin := filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", bin, pkg)
	cmd.Stdin = nil
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", pkg, err, out)
	}
	return bin
}

// buildIn is build for a package of the module in dir.
func buildIn(t *testing.T, dir, pkg, bin string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", bin, pkg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s in %s: %v\n%s", pkg, dir, err, out)
	}
}

// TestEquivalence builds the three variants of each pilot and requires the
// hand-written one (min) and the hamadryad one (ham) to answer every case of
// the table exactly as upstream cobra does: same standard output, same
// standard error, same exit status.
func TestEquivalence(t *testing.T) {
	dir := t.TempDir()
	for pilot, list := range cases {
		up := build(t, dir, "./"+pilot+"/up", pilot+"-up")
		others := map[string]string{
			"ham": build(t, dir, "./"+pilot+"/ham", pilot+"-ham"),
			"min": build(t, dir, "./"+pilot+"/min", pilot+"-min"),
		}
		for _, args := range list {
			want := run(t, up, args)
			for name, bin := range others {
				got := run(t, bin, args)
				if got != want {
					t.Errorf("%s %s %q:\n got %+v\nwant %+v", pilot, name, strings.Join(args, " "), got, want)
				}
			}
		}
	}
}

// TestPilotsMatch keeps fwimg/ham and stamp/ham the same program as the
// upstream pilot with the import line changed: a hamadryad variant that drifted
// would be measuring another tree.
func TestPilotsMatch(t *testing.T) {
	for _, pilot := range []string{"fwimg", "stamp"} {
		up, err := os.ReadFile(filepath.Join(pilot, "up", "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		ham, err := os.ReadFile(filepath.Join(pilot, "ham", "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		norm := func(b []byte) string {
			var keep []string
			for _, l := range strings.Split(string(b), "\n") {
				if strings.Contains(l, `"github.com/spf13/cobra"`) || strings.Contains(l, `"github.com/go-hamadryad/hamadryad/cobra"`) {
					l = "IMPORT"
				}
				keep = append(keep, strings.TrimSpace(l))
			}
			return strings.Join(keep, "\n")
		}
		// imports are sorted by gofmt, so compare the bodies after the import block
		u, h := norm(up), norm(ham)
		marker := "type opts"
		if pilot == "stamp" {
			marker = "const long"
		}
		iu, ih := strings.Index(u, marker), strings.Index(h, marker)
		if iu < 0 || ih < 0 {
			t.Fatalf("%s: marker %q not found", pilot, marker)
		}
		u, h = u[iu:], h[ih:]
		if u != h {
			t.Errorf("%s/ham differs from %s/up beyond the import line", pilot, pilot)
		}
	}
}
