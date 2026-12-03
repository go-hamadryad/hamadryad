package main

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	modzip "golang.org/x/mod/zip"
)

// The published form of the drop-in: a consumer replaces github.com/spf13/cobra
// and github.com/spf13/pflag by a MODULE PATH and a version, not by a directory.
// The module reference says the replacement's go.mod must still declare the
// path it replaces (https://go.dev/ref/mod#go-mod-file-replace): the drop-in
// modules do, and live at <root module>/dropin/<name>, tagged
// dropin/<name>/vX.Y.Z. This test serves the committed modules from a file://
// module proxy under those paths and builds a consumer through them. The
// consumer's go.sum carries the hashes of the served modules, so the go command
// verifies them; no checksum database is bypassed.
func TestReplaceByModulePathBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module with a proxy")
	}
	root := checkout(t)
	const ver = "v0.0.1"
	proxy := t.TempDir()
	var sums strings.Builder
	for _, name := range []string{"cobra", "pflag"} {
		mp := modPath + "/dropin/" + name
		dir := filepath.Join(proxy, filepath.FromSlash(mp), "@v")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		zipPath := filepath.Join(dir, ver+".zip")
		zf, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := modzip.CreateFromDir(zf, module.Version{Path: mp, Version: ver}, filepath.Join(root, "dropin", name)); err != nil {
			t.Fatal(err)
		}
		if err := zf.Close(); err != nil {
			t.Fatal(err)
		}
		gomod, err := os.ReadFile(filepath.Join(root, "dropin", name, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, "list"), ver+"\n")
		write(t, filepath.Join(dir, ver+".info"), `{"Version":"`+ver+`","Time":"2026-12-03T00:00:00Z"}`)
		write(t, filepath.Join(dir, ver+".mod"), string(gomod))
		zh, err := dirhash.HashZip(zipPath, dirhash.Hash1)
		if err != nil {
			t.Fatal(err)
		}
		mh, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(gomod)), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		sums.WriteString(mp + " " + ver + " " + zh + "\n" + mp + " " + ver + "/go.mod " + mh + "\n")
	}
	// The module cache is the test's own, so the fake version never reaches
	// the machine's; its files are read-only, so make them removable.
	cache := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(cache, func(p string, d fs.DirEntry, err error) error {
			if err == nil {
				_ = os.Chmod(p, 0o777)
			}
			return nil
		})
	})
	app := t.TempDir()
	write(t, filepath.Join(app, "go.mod"), "module example.com/app\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.10.2\n")
	write(t, filepath.Join(app, "main.go"), "package main\n\nimport (\n\t\"os\"\n\n\t\"github.com/spf13/cobra\"\n\t\"github.com/spf13/cobra/doc\"\n\t\"github.com/spf13/pflag\"\n)\n\nfunc main() {\n\tc := &cobra.Command{Use: \"x\", Run: func(*cobra.Command, []string) {}}\n\tvar s string\n\tc.Flags().StringVar(&s, \"s\", \"\", \"u\")\n\t_ = pflag.CommandLine\n\tif len(os.Args) > 1 && os.Args[1] == \"doc\" {\n\t\t_ = doc.GenMarkdown(c, os.Stdout)\n\t\treturn\n\t}\n\t_ = c.Execute()\n}\n")
	mode := "-mod=mod"
	run := func(args ...string) string {
		cmd := exec.Command("go", args...)
		cmd.Dir = app
		cmd.Env = append(os.Environ(), "GOFLAGS="+mode, "GOWORK=off", "GOTOOLCHAIN=local", "GOMODCACHE="+cache,
			"GOPROXY=file://"+proxy+",https://proxy.golang.org")
		var b bytes.Buffer
		cmd.Stdout, cmd.Stderr = &b, &b
		if err := cmd.Run(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, b.String())
		}
		return b.String()
	}
	// The consumer as it is before the drop-in: tidied against upstream cobra
	// v1.10.2. Then ONLY the two replace lines (and the hashes of the served
	// modules) are added, and the default -mod=readonly must build it: the
	// shim's requirements may not ask the consumer's go.mod for anything.
	run("mod", "tidy")
	gomod, err := os.ReadFile(filepath.Join(app, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "github.com/spf13/pflag " + pflagRequire; !strings.Contains(string(gomod), want) {
		t.Fatalf("go.mod tidied against upstream cobra:\n%s\nwant %q: pflagRequire is not what upstream cobra requires", gomod, want)
	}
	gosum, err := os.ReadFile(filepath.Join(app, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(app, "go.sum"), string(gosum)+sums.String())
	write(t, filepath.Join(app, "go.mod"), string(gomod)+
		"\nreplace github.com/spf13/cobra => "+modPath+"/dropin/cobra "+ver+"\n\n"+
		"replace github.com/spf13/pflag => "+modPath+"/dropin/pflag "+ver+"\n")
	mode = "-mod=readonly"
	run("build", "-o", "app.bin", ".")
	out := run("list", "-m", "-f", "{{.Path}} {{.Replace}}", "github.com/spf13/cobra", "github.com/spf13/pflag")
	for _, want := range []string{"github.com/spf13/cobra " + modPath + "/dropin/cobra " + ver, "github.com/spf13/pflag " + modPath + "/dropin/pflag " + ver} {
		if !strings.Contains(out, want) {
			t.Errorf("go list -m:\n%s\nwant a line %q: the build did not go through the drop-in", out, want)
		}
	}
}
