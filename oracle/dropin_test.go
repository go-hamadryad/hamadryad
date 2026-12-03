package oracle

// Step 4 of go-hamadryad/hamadryad#28: the drop-in modules in ../dropin. One
// upstream-style program (testdata/dropinapp, imports of spf13/cobra, pflag and
// cobra/doc) is built three ways: against upstream cobra v1.10.2 / pflag
// v1.1.0, against the drop-in modules by go.mod replace with its source
// unchanged, and, as the start-up baseline, against hamadryad by import path
// (the same source with only its import lines rewritten). Outputs must match
// upstream; start-up allocations must equal the import-path build.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const hamadryad = "github.com/go-hamadryad/hamadryad"

type built struct {
	bin string
	dir string
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func writeFile(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func goCmd(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append([]string{"GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0"}, env...)...)
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	if err := cmd.Run(); err != nil {
		t.Fatalf("go %s in %s: %v\n%s", strings.Join(args, " "), dir, err, b.String())
	}
	return b.String()
}

// buildApp builds testdata/dropinapp in a fresh module whose go.mod is
// gomod(root). When toHamadryad is set the import lines name hamadryad's
// packages: the import-path build.
func buildApp(t *testing.T, gomod string, toHamadryad bool, tags string) built {
	t.Helper()
	dir := t.TempDir()
	sum, err := os.ReadFile("go.sum")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), []byte(gomod))
	writeFile(t, filepath.Join(dir, "go.sum"), sum)
	rw := strings.NewReplacer(
		`"github.com/spf13/cobra/doc"`, `"`+hamadryad+`/cobra/doc"`,
		`"github.com/spf13/cobra"`, `"`+hamadryad+`/cobra"`,
		`"github.com/spf13/pflag"`, `"`+hamadryad+`/pflag"`,
	)
	for _, f := range []string{"main.go", "nobridge.go", "bridge.go"} {
		b, err := os.ReadFile(filepath.Join("testdata", "dropinapp", f))
		if err != nil {
			t.Fatal(err)
		}
		if toHamadryad {
			b = []byte(rw.Replace(string(b)))
		}
		writeFile(t, filepath.Join(dir, f), b)
	}
	bin := filepath.Join(dir, "app.bin")
	args := []string{"build", "-buildvcs=false", "-o", bin}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	goCmd(t, dir, nil, append(args, ".")...)
	return built{bin: bin, dir: dir}
}

const upstreamReq = `
require (
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
)
`

func upstreamMod() string { return "module example.com/app\n\ngo 1.27.4\n" + upstreamReq }

func dropinMod(root, pflagDir string) string {
	return upstreamMod() +
		"\nreplace github.com/spf13/cobra => " + filepath.Join(root, "dropin", "cobra") + "\n" +
		"\nreplace github.com/spf13/pflag => " + filepath.Join(root, "dropin", pflagDir) + "\n"
}

func importPathMod(root string) string {
	return "module example.com/app\n\ngo 1.27.4\n\nrequire (\n\t" + hamadryad + " v0.5.2\n\t" + hamadryad + "/cobra/doc v0.0.0-00010101000000-000000000000\n)\n" +
		"\nreplace " + hamadryad + " => " + root + "\n" +
		"\nreplace " + hamadryad + "/cobra/doc => " + filepath.Join(root, "cobra", "doc") + "\n"
}

type result struct {
	out, err string
	code     int
}

func runBin(t *testing.T, bin string, env []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append([]string{"HOME=" + t.TempDir()}, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("%s %v: %v", bin, args, err)
		}
		code = ee.ExitCode()
	}
	return result{o.String(), e.String(), code}
}

var plainScenarios = [][]string{
	{"--help"},
	{"--version"},
	{"serve", "--help"},
	{"serve", "-p", "99", "--name", "n", "--addr", "::1", "--net", "10.0.0.0/8", "--tags", "x,y", "--timeout", "2m", "-lll", "--ratio", "1.5", "--hex", "cafe", "--when", "2026-01-02T03:04:05Z", "t"},
	{"run", "--name", "n", "--pkglevel", "set", "--verbose"},
	{"serve", "--name", "n", "--old", "v"},
	{"serve"},
	{"serve", "--name", "n", "--a", "--b"},
	{"serve", "--name", "n", "--addr", "nope"},
	{"serve", "--name", "n", "--unknown"},
	{"serve", "--name", "n", "x", "y"},
	{"echo"},
	{"echo", "a", "b"},
	{"fail"},
	{"nosuch"},
	{"help", "serve"},
	{"completion", "bash"},
	{"completion", "zsh"},
	{"completion", "fish"},
	{"completion", "powershell"},
	{"__complete", "serve", ""},
	{"__complete", "serve", "--name", ""},
	{"__complete", "serve", "--p"},
	{"__complete", ""},
	{"docs", "md"},
	{"docs", "man"},
	{"docs", "yaml"},
	{"docs", "rest"},
}

var bridgeScenarios = [][]string{
	{"--help"},
	{"serve", "--help"},
	{"serve", "--name", "n", "--gostr", "v", "--gobool", "--goint", "9"},
	{"serve", "--name", "n", "--goint", "x"},
	{"serve", "--name", "n"},
}

func compare(t *testing.T, up, di built, scenarios [][]string) {
	t.Helper()
	for _, args := range scenarios {
		want := runBin(t, up.bin, nil, args...)
		got := runBin(t, di.bin, nil, args...)
		if got != want {
			t.Errorf("app %s:\n--- upstream (exit %d)\n%s%s\n--- drop-in (exit %d)\n%s%s",
				strings.Join(args, " "), want.code, want.out, want.err, got.code, got.out, got.err)
		}
	}
}

func TestDropInOutputsMatchUpstream(t *testing.T) {
	if testing.Short() {
		t.Skip("builds three programs")
	}
	root := repoRoot(t)
	up := buildApp(t, upstreamMod(), false, "")
	di := buildApp(t, dropinMod(root, "pflag"), false, "")
	compare(t, up, di, plainScenarios)
	// A control: the comparison sees a difference when there is one.
	if a, b := runBin(t, up.bin, nil, "--help"), runBin(t, up.bin, nil, "--version"); a == b {
		t.Fatal("control: two different commands printed the same")
	}
}

func TestDropInBridgeOutputsMatchUpstream(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two programs")
	}
	root := repoRoot(t)
	up := buildApp(t, upstreamMod(), false, "bridge")
	di := buildApp(t, dropinMod(root, "pflag-bridge"), false, "bridge")
	compare(t, up, di, bridgeScenarios)
	compare(t, up, di, plainScenarios[:4])
	if r := runBin(t, di.bin, nil, "serve", "--name", "n", "--gostr", "v", "--goint", "9"); r.code != 0 || !strings.Contains(r.out, "serve") {
		t.Errorf("the bridge flags do not parse: %+v", r)
	}
}

// The lean drop-in must not make a program that does not use the bridge pay
// for std flag, and the bridge module must (the control).
func TestDropInLeanDoesNotLinkStdFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	root := repoRoot(t)
	has := func(gomod string) bool {
		di := buildApp(t, gomod, false, "")
		out := goCmd(t, di.dir, nil, "list", "-deps", "github.com/spf13/pflag", "github.com/spf13/cobra")
		return containsLine(out, "flag")
	}
	if has(dropinMod(root, "pflag")) {
		t.Error("the lean drop-in links std flag")
	}
	if !has(dropinMod(root, "pflag-bridge")) {
		t.Error("control: the bridge drop-in must link std flag, or this test sees nothing")
	}
}

func containsLine(s, line string) bool {
	for _, l := range strings.Fields(s) {
		if l == line {
			return true
		}
	}
	return false
}

var allocRE = regexp.MustCompile(`ALLOCS init=(\d+) build=(\d+)`)

// minAllocs runs the program n times and returns the least allocation counts:
// the runtime may add one in the background, never remove one.
func minAllocs(t *testing.T, bin string, n int) (init, build int) {
	t.Helper()
	init, build = -1, -1
	for i := 0; i < n; i++ {
		r := runBin(t, bin, []string{"DROPIN_ALLOCS=1", "GOMAXPROCS=1", "GOGC=off"})
		m := allocRE.FindStringSubmatch(r.err)
		if m == nil {
			t.Fatalf("no ALLOCS line: %+v", r)
		}
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if init < 0 || a < init {
			init = a
		}
		if build < 0 || b < build {
			build = b
		}
	}
	return
}

func TestDropInStartupAllocsEqualImportPath(t *testing.T) {
	if testing.Short() {
		t.Skip("builds three programs")
	}
	root := repoRoot(t)
	up := buildApp(t, upstreamMod(), false, "")
	di := buildApp(t, dropinMod(root, "pflag"), false, "")
	ip := buildApp(t, importPathMod(root), true, "")
	ui, ub := minAllocs(t, up.bin, 9)
	di0, db := minAllocs(t, di.bin, 9)
	ii, ib := minAllocs(t, ip.bin, 9)
	t.Logf("allocations before main / building the tree: upstream %d / %d; drop-in %d / %d; import path %d / %d", ui, ub, di0, db, ii, ib)
	if di0 != ii || db != ib {
		t.Errorf("drop-in %d/%d allocations, import-path build %d/%d: the drop-in must add none", di0, db, ii, ib)
	}
	// The documented cost of the bridge flavor: std flag's initialisation.
	br := buildApp(t, dropinMod(root, "pflag-bridge"), false, "")
	bi, bb := minAllocs(t, br.bin, 9)
	t.Logf("pflag-bridge flavor, bridge unused: %d / %d (the lean one: %d / %d)", bi, bb, di0, db)
	if bi <= di0 {
		t.Errorf("the bridge flavor allocates %d before main, the lean one %d: the documented cost is not what is measured", bi, di0)
	}
	// The control: the probe distinguishes builds (upstream cobra allocates more).
	if ui == ii && ub == ib {
		t.Errorf("control: upstream and hamadryad counted the same (%d/%d): the probe sees nothing", ui, ub)
	}
}
