package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// goDirective is the go directive the committed drop-in modules carry (shimgen's
// default).
const goDirective = "1.24"

func checkout(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cobra", "command.go")); err != nil {
		t.Skipf("not inside a hamadryad checkout: %v", err)
	}
	return root
}

// files maps each file under dir to its content, by slash path.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		m[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestDropInModulesAreUpToDate is the gate on the committed ../../../../dropin:
// they are generated, and a change to cobra/, pflag/ or shimgen that does not
// regenerate them fails here (regenerate with
// `go run ./cmd/shimgen --src ../.. --out ../../dropin` in tools/clistart).
func TestDropInModulesAreUpToDate(t *testing.T) {
	root := checkout(t)
	out := t.TempDir()
	if _, err := generate(root, out, goDirective); err != nil {
		t.Fatal(err)
	}
	for _, mod := range modules {
		want := files(t, filepath.Join(out, mod.dir))
		got := files(t, filepath.Join(root, "dropin", mod.dir))
		if len(want) < 10 {
			t.Fatalf("%s: generated only %d files: the comparison sees nothing", mod.dir, len(want))
		}
		for name, w := range want {
			g, ok := got[name]
			switch {
			case !ok:
				t.Errorf("dropin/%s/%s is missing: regenerate", mod.dir, name)
			case g != w:
				t.Errorf("dropin/%s/%s is stale: regenerate", mod.dir, name)
			}
		}
		for name := range got {
			// go.sum is what go mod tidy writes for the generated go.mod (the
			// repository's modtidy gate wants it); shimgen cannot compute hashes.
			if _, ok := want[name]; !ok && name != "go.sum" {
				t.Errorf("dropin/%s/%s is not generated: remove it or regenerate", mod.dir, name)
			}
		}
	}
}
