package cobra

import (
	"os/exec"
	"strings"
	"testing"
)

// deps returns the import paths pkg depends on, itself included, with test
// files left out: what a binary importing pkg links in.
func deps(t *testing.T, pkg string) map[string]bool {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}
	m := map[string]bool{}
	for _, l := range strings.Fields(string(out)) {
		m[l] = true
	}
	if len(m) < 2 {
		t.Fatalf("go list -deps %s printed %d packages: it read nothing", pkg, len(m))
	}
	return m
}

// These guards live in package cobra, not in pflag, on purpose: go test caches
// a result keyed on the test binary, and `go list` runs in a subprocess the
// cache cannot see. This binary links cobra (and so pflag), so any change to
// either invalidates the cached pass.

// TestNoRegexpInCobraDeps fails if package cobra gains the std regexp package
// among its dependencies, directly or through another package: upstream cobra
// compiles a package-level regexp at start (some 28 µs and 258 KB for an empty
// root), which configEnvVar avoids with a loop (substNonEnvChars).
func TestNoRegexpInCobraDeps(t *testing.T) {
	// The control: the check must see regexp arriving through ANOTHER package
	// (go/build imports go/doc, which imports regexp), not only itself.
	c := deps(t, "go/build")
	if !c["regexp"] || !c["go/doc"] {
		t.Fatal("control: go/build must reach regexp through go/doc, or this test sees nothing")
	}
	if deps(t, "github.com/go-hamadryad/hamadryad/cobra")["regexp"] {
		t.Error("cobra depends on the std regexp package")
	}
}

// TestNoStdFlagInCobraDeps is the cobra half of the std flag guard (pflag's
// half is in package pflag): every binary importing cobra would pay flag's
// initialisation (2 allocations, some 53 KB) before main; the bridge is
// pflag/goflag.
func TestNoStdFlagInCobraDeps(t *testing.T) {
	// The control: flag arriving through another package, pflag/goflag.
	if !deps(t, "github.com/go-hamadryad/hamadryad/pflag/goflag")["flag"] {
		t.Fatal("control: pflag/goflag must depend on std flag, or this test sees nothing")
	}
	if deps(t, "github.com/go-hamadryad/hamadryad/cobra")["flag"] {
		t.Error("cobra depends on the std flag package")
	}
}
