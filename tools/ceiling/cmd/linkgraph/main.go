// Command linkgraph measures what the start-up binary of a hamadryad pilot
// links. See design/link-graph.md.
//
//	linkgraph variants build --repo . --out DIR   build ham, up, min and every variant for linux/amd64
//	linkgraph size diff BASE OTHER                per-package loaded bytes, OTHER minus BASE
//	linkgraph deps reflect FILE.dumpdep           ReflectMethod symbols and how they are reached
//	linkgraph deps chain FILE.dumpdep SYMBOL      how a symbol is reached
//	linkgraph init report FILE                    packages of a GODEBUG=inittrace=1 trace
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/go-hamadryad/hamadryad/tools/ceiling/internal/linkgraph"
)

// goBuild builds pkg in dir for linux/amd64, writing -dumpdep to dump. A test
// replaces it.
var goBuild = func(dir, pkg, out string, dump io.Writer) error {
	c := exec.Command("go", "build", "-trimpath", "-ldflags=-dumpdep", "-o", out, pkg)
	c.Dir = dir
	c.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
	c.Stdout, c.Stderr = dump, dump
	return c.Run()
}

// variants lists the variants of ham to build. A test replaces it.
var variants = linkgraph.Variants

// buildAll writes <out>/<pilot>-<name> and its .dumpdep for up, min, bare and
// every variant of ham.
func buildAll(repo, out string, w io.Writer) error {
	ceiling := filepath.Join(repo, "tools/ceiling")
	one := func(dir, pkg, name string) error {
		bin := filepath.Join(out, name)
		f, err := os.Create(bin + ".dumpdep")
		if err != nil {
			return err
		}
		defer f.Close()
		if err := goBuild(dir, pkg, bin, f); err != nil {
			return fmt.Errorf("build %s: %w (see %s)", name, err, f.Name())
		}
		content, err := os.ReadFile(bin)
		if err != nil {
			return err
		}
		loaded := uint64(0)
		if s, err := linkgraph.ReadSizes(bin); err == nil {
			for _, n := range s.Sections {
				loaded += n
			}
		}
		fmt.Fprintf(w, "%-18s file %9d  loaded %9d\n", name, len(content), loaded)
		return nil
	}
	targets := [][3]string{{ceiling, "./bare", "bare"}}
	for _, p := range []string{"fwimg", "stamp"} {
		for _, v := range []string{"up", "min"} {
			targets = append(targets, [3]string{ceiling, "./" + p + "/" + v, p + "-" + v})
		}
	}
	for _, v := range variants() {
		dir, err := linkgraph.Generate(repo, filepath.Join(out, "src", v.Name), v)
		if err != nil {
			return err
		}
		for _, p := range []string{"fwimg", "stamp"} {
			targets = append(targets, [3]string{dir, "./" + p + "/ham", p + "-" + v.Name})
		}
	}
	for _, t := range targets {
		if err := one(t[0], t[1], t[2]); err != nil {
			return err
		}
	}
	return nil
}

// printDiff writes the sections and packages whose loaded size differs.
func printDiff(w io.Writer, base, other linkgraph.Sizes) {
	for _, t := range []struct {
		title string
		a, b  map[string]uint64
	}{{"section", base.Sections, other.Sections}, {"package", base.Packages, other.Packages}, {"unsymbolled", base.Unsymbolled, other.Unsymbolled}} {
		names := map[string]int64{}
		total := int64(0)
		for n, v := range t.a {
			names[n] -= int64(v)
		}
		for n, v := range t.b {
			names[n] += int64(v)
		}
		keys := make([]string, 0, len(names))
		for n, v := range names {
			total += v
			if v != 0 {
				keys = append(keys, n)
			}
		}
		slices.SortFunc(keys, func(a, b string) int {
			if names[a] != names[b] {
				return int(names[b] - names[a])
			}
			return strings.Compare(a, b)
		})
		fmt.Fprintf(w, "== %s (total %+d)\n", t.title, total)
		for _, n := range keys {
			fmt.Fprintf(w, "%+9d %s\n", names[n], n)
		}
	}
}

// printTable writes one row per package and one column per binary, the rows
// that differ most between the first and the last first. A row is left out if
// all columns are equal or all are under min.
func printTable(w io.Writer, paths []string, all []linkgraph.Sizes, min uint64) {
	names := map[string]bool{}
	for _, s := range all {
		for n := range s.Packages {
			names[n] = true
		}
	}
	var keys []string
	for n := range names {
		show, differ := false, false
		for _, s := range all {
			show = show || s.Packages[n] >= min
			differ = differ || s.Packages[n] != all[0].Packages[n]
		}
		if show && (differ || len(all) == 1) {
			keys = append(keys, n)
		}
	}
	delta := func(n string) int64 { return int64(all[0].Packages[n]) - int64(all[len(all)-1].Packages[n]) }
	slices.SortFunc(keys, func(a, b string) int {
		if x, y := delta(a), delta(b); x != y {
			return int(y - x)
		}
		return strings.Compare(a, b)
	})
	row := func(name string, get func(linkgraph.Sizes) uint64) {
		fmt.Fprintf(w, "%-42s", name)
		for _, s := range all {
			fmt.Fprintf(w, " %9d", get(s))
		}
		fmt.Fprintln(w)
	}
	for _, p := range paths {
		fmt.Fprintf(w, "# %s\n", filepath.Base(p))
	}
	for _, n := range keys {
		row(n, func(s linkgraph.Sizes) uint64 { return s.Packages[n] })
	}
	for _, sec := range []string{".text", ".gopclntab", ".go.type", ".rodata", ".noptrdata", ".data"} {
		row("section "+sec, func(s linkgraph.Sizes) uint64 { return s.Sections[sec] })
	}
	row("loaded total", func(s linkgraph.Sizes) uint64 {
		var n uint64
		for _, v := range s.Sections {
			n += v
		}
		return n
	})
}

func readDeps(path string) (linkgraph.Deps, error) {
	f, err := os.Open(path)
	if err != nil {
		return linkgraph.Deps{}, err
	}
	defer f.Close()
	d, err := linkgraph.ReadDeps(f)
	if err == nil && len(d.Parent) == 0 {
		err = fmt.Errorf("%s: no dependency edge: not a -dumpdep output", path)
	}
	return d, err
}

func RootCmd() *cobra.Command {
	root := &cobra.Command{Use: "linkgraph", Short: "Measure what a pilot links", SilenceUsage: true}
	group := func(use string, sub *cobra.Command) {
		g := &cobra.Command{Use: use, Short: use}
		g.AddCommand(sub)
		root.AddCommand(g)
	}

	var repo, out string
	build := &cobra.Command{Use: "build", Short: "Build the pilots and their variants", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if out == "" {
				return fmt.Errorf("--out is required (a durable directory, never /tmp)")
			}
			absRepo, err := filepath.Abs(repo)
			if err != nil {
				return err
			}
			abs, err := filepath.Abs(out)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				return err
			}
			return buildAll(absRepo, abs, c.OutOrStdout())
		}}
	build.Flags().StringVar(&repo, "repo", ".", "root of the hamadryad clone")
	build.Flags().StringVar(&out, "out", "", "directory for the trees, binaries and dumps")
	group("variants", build)

	size := &cobra.Command{Use: "size", Short: "Loaded bytes of binaries"}
	var min uint64
	table := &cobra.Command{Use: "table BINARY...", Short: "Package bytes of each binary, one column each", Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			var all []linkgraph.Sizes
			for _, p := range a {
				s, err := linkgraph.ReadSizes(p)
				if err != nil {
					return err
				}
				all = append(all, s)
			}
			printTable(c.OutOrStdout(), a, all, min)
			return nil
		}}
	table.Flags().Uint64Var(&min, "min", 1000, "hide packages under this size in every binary, and equal ones")
	size.AddCommand(table)
	root.AddCommand(size)

	size.AddCommand(&cobra.Command{Use: "diff BASE OTHER", Short: "Loaded bytes, OTHER minus BASE", Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, a []string) error {
			x, err := linkgraph.ReadSizes(a[0])
			if err != nil {
				return err
			}
			y, err := linkgraph.ReadSizes(a[1])
			if err != nil {
				return err
			}
			printDiff(c.OutOrStdout(), x, y)
			return nil
		}})

	deps := &cobra.Command{Use: "deps", Short: "Read a -dumpdep output"}
	deps.AddCommand(&cobra.Command{Use: "reflect FILE", Short: "ReflectMethod symbols", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			d, err := readDeps(a[0])
			if err != nil {
				return err
			}
			w := c.OutOrStdout()
			fmt.Fprintf(w, "%d ReflectMethod symbol(s)\n", len(d.ReflectMethod))
			for _, s := range d.ReflectMethod {
				fmt.Fprintf(w, "%s\n  %s\n", s, strings.Join(d.Chain(s), "\n  -> "))
			}
			return nil
		}})
	deps.AddCommand(&cobra.Command{Use: "chain FILE SYMBOL", Short: "How SYMBOL is reached", Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, a []string) error {
			d, err := readDeps(a[0])
			if err != nil {
				return err
			}
			if _, ok := d.Parent[a[1]]; !ok {
				return fmt.Errorf("%s is not reached", a[1])
			}
			fmt.Fprintln(c.OutOrStdout(), strings.Join(d.Chain(a[1]), "\n-> "))
			return nil
		}})
	root.AddCommand(deps)

	group("init", &cobra.Command{Use: "report FILE", Short: "Packages of an inittrace", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, a []string) error {
			f, err := os.Open(a[0])
			if err != nil {
				return err
			}
			defer f.Close()
			in, err := linkgraph.ReadInit(f)
			if err != nil {
				return err
			}
			if len(in) == 0 {
				return fmt.Errorf("%s: no init line: not an inittrace", a[0])
			}
			var b, n uint64
			for _, i := range in {
				b, n = b+i.Bytes, n+i.Allocs
				fmt.Fprintf(c.OutOrStdout(), "%-55s %7d bytes %5d allocs\n", i.Package, i.Bytes, i.Allocs)
			}
			fmt.Fprintf(c.OutOrStdout(), "total %d packages %d bytes %d allocs\n", len(in), b, n)
			return nil
		}})
	return root
}

var osExit = os.Exit

func main() {
	if err := RootCmd().Execute(); err != nil {
		osExit(1)
	}
}
