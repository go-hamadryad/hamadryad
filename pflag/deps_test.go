package pflag_test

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

// TestNoRegexpInCobraDeps fails if package cobra or pflag gains the std regexp
// package among its dependencies: upstream cobra compiles a package-level
// regexp at start (some 28 µs and 258 KB for an empty root), which cobra's
// configEnvVar avoids with a loop (substNonEnvChars, fuzzed against regexp).
func TestNoRegexpInCobraDeps(t *testing.T) {
	// The control: the check must be able to see the import when it is there.
	if !deps(t, "regexp")["regexp"] {
		t.Fatal("control: regexp must depend on itself, or this test sees nothing")
	}
	for _, pkg := range []string{
		"github.com/go-hamadryad/hamadryad/pflag",
		"github.com/go-hamadryad/hamadryad/cobra",
	} {
		if deps(t, pkg)["regexp"] {
			t.Errorf("%s depends on the std regexp package", pkg)
		}
	}
}

// TestNoStdFlagInPflagOrCobraDeps fails if package pflag or package cobra
// gains the std flag package among its dependencies, directly or through
// another package. Every binary that imports it pays flag's initialisation
// (2 allocations, some 53 KB) before main; the bridge to std flag is
// pflag/goflag, which a program imports only if it wants it.
func TestNoStdFlagInPflagOrCobraDeps(t *testing.T) {
	// The control: the check must be able to see the import when it is there.
	if !deps(t, "github.com/go-hamadryad/hamadryad/pflag/goflag")["flag"] {
		t.Fatal("control: pflag/goflag must depend on std flag, or this test sees nothing")
	}
	for _, pkg := range []string{
		"github.com/go-hamadryad/hamadryad/pflag",
		"github.com/go-hamadryad/hamadryad/cobra",
	} {
		if deps(t, pkg)["flag"] {
			t.Errorf("%s depends on the std flag package", pkg)
		}
	}
}
