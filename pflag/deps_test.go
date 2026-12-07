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

// The cobra halves of these guards are in package cobra (deps_test.go there):
// this test binary does not link cobra, so a cached pass here would survive a
// change to cobra, `go list` being a subprocess the test cache cannot see.

// TestNoRegexpInPflagDeps fails if package pflag gains the std regexp package
// among its dependencies, directly or through another package.
func TestNoRegexpInPflagDeps(t *testing.T) {
	// The control: regexp arriving through ANOTHER package (go/build imports
	// go/doc, which imports regexp).
	c := deps(t, "go/build")
	if !c["regexp"] || !c["go/doc"] {
		t.Fatal("control: go/build must reach regexp through go/doc, or this test sees nothing")
	}
	if deps(t, "github.com/go-hamadryad/hamadryad/pflag")["regexp"] {
		t.Error("pflag depends on the std regexp package")
	}
}

// TestNoStdFlagInPflagDeps fails if package pflag gains the std flag package
// among its dependencies, directly or through another package. Every binary
// that imports it pays flag's initialisation (2 allocations, some 53 KB) before
// main; the bridge to std flag is pflag/goflag, which a program imports only if
// it wants it.
func TestNoStdFlagInPflagDeps(t *testing.T) {
	// The control: the check must be able to see the import when it is there.
	if !deps(t, "github.com/go-hamadryad/hamadryad/pflag/goflag")["flag"] {
		t.Fatal("control: pflag/goflag must depend on std flag, or this test sees nothing")
	}
	if deps(t, "github.com/go-hamadryad/hamadryad/pflag")["flag"] {
		t.Error("pflag depends on the std flag package")
	}
}
