package oracle

// cobra/doc is generated from the same command tree by upstream
// spf13/cobra/doc and by hamadryad's cobra/doc: man, markdown, reST and yaml,
// single pages and whole trees, must be byte-identical.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	oursdoc "github.com/go-hamadryad/hamadryad/cobra/doc"
	upstream "github.com/spf13/cobra"
	upstreamdoc "github.com/spf13/cobra/doc"
)

// node describes a command once; both builders read it.
type node struct {
	use, short, long, example string
	aliases                   []string
	hidden                    bool
	deprecated                string
	annotations               map[string]string
	run                       bool
	local                     bool // adds local flags
	persistent                bool // adds persistent flags
	kids                      []node
}

func docTree() node {
	return node{
		use: "root", short: "Root short", long: "Root long.\n\nSecond paragraph with <angle> & `code` and a_b_c.",
		example: "  root --verbose\n  root sub", run: true, persistent: true, local: true, aliases: []string{"r"},
		kids: []node{
			{use: "sub [flags] <arg>", short: "Sub short", long: "Sub long\n  indented line", run: true, local: true,
				example: "root sub x", annotations: map[string]string{"k": "v"},
				kids: []node{
					{use: "leaf", short: "Leaf short", long: "Leaf long", run: true, persistent: true, local: true},
					{use: "old", short: "Old", run: true, deprecated: "use leaf"},
				}},
			{use: "empty", short: "No run, no long"},
			{use: "hid", short: "Hidden", run: true, hidden: true},
			{use: "with_under", short: "Underscore name", long: "x: y\n# z", run: true, aliases: []string{"wu", "w_u"}},
		},
	}
}

func buildUp(n node) *upstream.Command {
	c := &upstream.Command{Use: n.use, Short: n.short, Long: n.long, Example: n.example, Aliases: n.aliases,
		Hidden: n.hidden, Deprecated: n.deprecated, Annotations: n.annotations}
	if n.run {
		c.Run = func(*upstream.Command, []string) {}
	}
	if n.persistent {
		c.PersistentFlags().BoolP("verbose", "v", false, "be `chatty` about it")
		c.PersistentFlags().String("hiddenp", "", "hidden persistent")
		_ = c.PersistentFlags().MarkHidden("hiddenp")
	}
	if n.local {
		c.Flags().StringP("name", "n", "dflt", "the name\nsecond line")
		c.Flags().Int("count", 3, "a count")
		c.Flags().StringSlice("list", []string{"a", "b"}, "a list")
		c.Flags().Bool("old", false, "deprecated flag")
		_ = c.Flags().MarkDeprecated("old", "do not use")
		c.Flags().Duration("wait", time.Second, "how long")
	}
	for _, k := range n.kids {
		c.AddCommand(buildUp(k))
	}
	c.DisableAutoGenTag = true
	return c
}

func buildOurs(n node) *ours.Command {
	c := &ours.Command{Use: n.use, Short: n.short, Long: n.long, Example: n.example, Aliases: n.aliases,
		Hidden: n.hidden, Deprecated: n.deprecated, Annotations: n.annotations}
	if n.run {
		c.Run = func(*ours.Command, []string) {}
	}
	if n.persistent {
		c.PersistentFlags().BoolP("verbose", "v", false, "be `chatty` about it")
		c.PersistentFlags().String("hiddenp", "", "hidden persistent")
		_ = c.PersistentFlags().MarkHidden("hiddenp")
	}
	if n.local {
		c.Flags().StringP("name", "n", "dflt", "the name\nsecond line")
		c.Flags().Int("count", 3, "a count")
		c.Flags().StringSlice("list", []string{"a", "b"}, "a list")
		c.Flags().Bool("old", false, "deprecated flag")
		_ = c.Flags().MarkDeprecated("old", "do not use")
		c.Flags().Duration("wait", time.Second, "how long")
	}
	for _, k := range n.kids {
		c.AddCommand(buildOurs(k))
	}
	c.DisableAutoGenTag = true
	return c
}

func walkUp(c *upstream.Command, f func(*upstream.Command)) {
	f(c)
	for _, k := range c.Commands() {
		walkUp(k, f)
	}
}

func walkOurs(c *ours.Command, f func(*ours.Command)) {
	f(c)
	for _, k := range c.Commands() {
		walkOurs(k, f)
	}
}

func same(t *testing.T, what string, u, o []byte, uerr, oerr error) {
	t.Helper()
	if (uerr == nil) != (oerr == nil) {
		t.Errorf("%s: error mismatch: upstream %v, ours %v", what, uerr, oerr)
		return
	}
	if !bytes.Equal(u, o) {
		t.Errorf("%s differs\n--- upstream\n%s\n--- ours\n%s", what, u, o)
	}
	if len(u) == 0 && uerr == nil {
		t.Errorf("%s: empty output, the test would pass on nothing", what)
	}
}

func TestCobraDocSinglePages(t *testing.T) {
	u, o := buildUp(docTree()), buildOurs(docTree())
	var us []*upstream.Command
	var oc []*ours.Command
	walkUp(u, func(c *upstream.Command) { us = append(us, c) })
	walkOurs(o, func(c *ours.Command) { oc = append(oc, c) })
	if len(us) != len(oc) {
		t.Fatalf("trees differ: %d vs %d", len(us), len(oc))
	}
	date := time.Date(2020, 3, 4, 5, 6, 7, 0, time.UTC)
	for i := range us {
		name := us[i].CommandPath()
		var a, b bytes.Buffer

		a.Reset()
		b.Reset()
		ue := upstreamdoc.GenMarkdown(us[i], &a)
		oe := oursdoc.GenMarkdown(oc[i], &b)
		same(t, name+" markdown", a.Bytes(), b.Bytes(), ue, oe)

		a.Reset()
		b.Reset()
		link := func(s string) string { return "L(" + strings.ToUpper(s) + ")" }
		ue = upstreamdoc.GenMarkdownCustom(us[i], &a, link)
		oe = oursdoc.GenMarkdownCustom(oc[i], &b, link)
		same(t, name+" markdown custom", a.Bytes(), b.Bytes(), ue, oe)

		a.Reset()
		b.Reset()
		ue = upstreamdoc.GenReST(us[i], &a)
		oe = oursdoc.GenReST(oc[i], &b)
		same(t, name+" rest", a.Bytes(), b.Bytes(), ue, oe)

		a.Reset()
		b.Reset()
		ue = upstreamdoc.GenReSTCustom(us[i], &a, func(n, r string) string { return n + "|" + r })
		oe = oursdoc.GenReSTCustom(oc[i], &b, func(n, r string) string { return n + "|" + r })
		same(t, name+" rest custom", a.Bytes(), b.Bytes(), ue, oe)

		a.Reset()
		b.Reset()
		ue = upstreamdoc.GenYaml(us[i], &a)
		oe = oursdoc.GenYaml(oc[i], &b)
		same(t, name+" yaml", a.Bytes(), b.Bytes(), ue, oe)

		a.Reset()
		b.Reset()
		ue = upstreamdoc.GenMan(us[i], &upstreamdoc.GenManHeader{Title: "ROOT", Section: "3", Date: &date, Source: "src", Manual: "man"}, &a)
		oe = oursdoc.GenMan(oc[i], &oursdoc.GenManHeader{Title: "ROOT", Section: "3", Date: &date, Source: "src", Manual: "man"}, &b)
		same(t, name+" man", a.Bytes(), b.Bytes(), ue, oe)

		// A nil header takes the defaults, which carry no date once the tag is off.
		a.Reset()
		b.Reset()
		ue = upstreamdoc.GenMan(us[i], nil, &a)
		oe = oursdoc.GenMan(oc[i], nil, &b)
		same(t, name+" man nil header", a.Bytes(), b.Bytes(), ue, oe)
	}
}

// prep names the file, not the temporary directory it is written to.
func prep(s string) string { return "P-" + filepath.Base(s) }

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		m[e.Name()] = string(b)
	}
	return m
}

func TestCobraDocTrees(t *testing.T) {
	u, o := buildUp(docTree()), buildOurs(docTree())
	date := time.Date(2020, 3, 4, 5, 6, 7, 0, time.UTC)
	type gen struct {
		name string
		u, o func(dir string) error
	}
	gens := []gen{
		{"markdown", func(d string) error { return upstreamdoc.GenMarkdownTree(u, d) },
			func(d string) error { return oursdoc.GenMarkdownTree(o, d) }},
		{"markdown custom", func(d string) error {
			return upstreamdoc.GenMarkdownTreeCustom(u, d, prep, func(s string) string { return "L-" + s })
		}, func(d string) error {
			return oursdoc.GenMarkdownTreeCustom(o, d, prep, func(s string) string { return "L-" + s })
		}},
		{"rest", func(d string) error { return upstreamdoc.GenReSTTree(u, d) },
			func(d string) error { return oursdoc.GenReSTTree(o, d) }},
		{"yaml", func(d string) error { return upstreamdoc.GenYamlTree(u, d) },
			func(d string) error { return oursdoc.GenYamlTree(o, d) }},
		{"yaml custom", func(d string) error {
			return upstreamdoc.GenYamlTreeCustom(u, d, prep, func(s string) string { return "L-" + s })
		}, func(d string) error {
			return oursdoc.GenYamlTreeCustom(o, d, prep, func(s string) string { return "L-" + s })
		}},
		{"man", func(d string) error {
			return upstreamdoc.GenManTree(u, &upstreamdoc.GenManHeader{Title: "T", Section: "1", Date: &date}, d)
		}, func(d string) error {
			return oursdoc.GenManTree(o, &oursdoc.GenManHeader{Title: "T", Section: "1", Date: &date}, d)
		}},
	}
	for _, g := range gens {
		ud, od := t.TempDir(), t.TempDir()
		if ue, oe := g.u(ud), g.o(od); (ue == nil) != (oe == nil) {
			t.Fatalf("%s: error mismatch: %v vs %v", g.name, ue, oe)
		}
		um, om := readTree(t, ud), readTree(t, od)
		if len(um) < 4 {
			t.Errorf("%s: only %d files generated, the tree was not walked", g.name, len(um))
		}
		if len(um) != len(om) {
			t.Errorf("%s: file sets differ: %d vs %d", g.name, len(um), len(om))
		}
		for n, c := range um {
			if om[n] != c {
				t.Errorf("%s: %s differs\n--- upstream\n%s\n--- ours\n%s", g.name, n, c, om[n])
			}
		}
	}
}

func TestCobraDocFromOptsAndYamlCustom(t *testing.T) {
	u, o := buildUp(docTree()), buildOurs(docTree())
	date := time.Date(2020, 3, 4, 5, 6, 7, 0, time.UTC)
	for _, sep := range []string{"", "-", "."} {
		ud, od := t.TempDir(), t.TempDir()
		ue := upstreamdoc.GenManTreeFromOpts(u, upstreamdoc.GenManTreeOptions{
			Header: &upstreamdoc.GenManHeader{Title: "T", Section: "5", Date: &date}, Path: ud, CommandSeparator: sep})
		oe := oursdoc.GenManTreeFromOpts(o, oursdoc.GenManTreeOptions{
			Header: &oursdoc.GenManHeader{Title: "T", Section: "5", Date: &date}, Path: od, CommandSeparator: sep})
		if (ue == nil) != (oe == nil) {
			t.Fatalf("sep %q: error mismatch: %v vs %v", sep, ue, oe)
		}
		um, om := readTree(t, ud), readTree(t, od)
		if len(um) < 4 || len(um) != len(om) {
			t.Errorf("sep %q: %d vs %d files", sep, len(um), len(om))
		}
		for n, c := range um {
			if om[n] != c {
				t.Errorf("sep %q: %s differs\n--- upstream\n%s\n--- ours\n%s", sep, n, c, om[n])
			}
		}
	}

	var us []*upstream.Command
	var oc []*ours.Command
	walkUp(u, func(c *upstream.Command) { us = append(us, c) })
	walkOurs(o, func(c *ours.Command) { oc = append(oc, c) })
	for i := range us {
		var a, b bytes.Buffer
		ue := upstreamdoc.GenYamlCustom(us[i], &a, func(s string) string { return "L-" + s })
		oe := oursdoc.GenYamlCustom(oc[i], &b, func(s string) string { return "L-" + s })
		same(t, us[i].CommandPath()+" yaml custom", a.Bytes(), b.Bytes(), ue, oe)
	}
}

// The auto-generated tag carries today's date: with it on, both must agree
// (compared on the same day; the run is a few milliseconds).
func TestCobraDocAutoGenTag(t *testing.T) {
	u, o := buildUp(docTree()), buildOurs(docTree())
	u.DisableAutoGenTag, o.DisableAutoGenTag = false, false
	for _, g := range []struct {
		name string
		u    func(*bytes.Buffer) error
		o    func(*bytes.Buffer) error
	}{
		{"markdown", func(b *bytes.Buffer) error { return upstreamdoc.GenMarkdown(u, b) }, func(b *bytes.Buffer) error { return oursdoc.GenMarkdown(o, b) }},
		{"rest", func(b *bytes.Buffer) error { return upstreamdoc.GenReST(u, b) }, func(b *bytes.Buffer) error { return oursdoc.GenReST(o, b) }},
		{"man", func(b *bytes.Buffer) error { return upstreamdoc.GenMan(u, nil, b) }, func(b *bytes.Buffer) error { return oursdoc.GenMan(o, nil, b) }},
	} {
		var a, b bytes.Buffer
		ue, oe := g.u(&a), g.o(&b)
		same(t, g.name+" with auto-gen tag", a.Bytes(), b.Bytes(), ue, oe)
	}
}
