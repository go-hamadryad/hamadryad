package cobra

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

// treeFor builds a small CLI; mutate may change it before it is returned.
func treeFor(mutate func(root, sub *Command)) func() *Command {
	return func() *Command {
		root := &Command{Use: "tool", Short: "a tool", Long: "a tool that does things", Version: "1.2.3"}
		sub := &Command{Use: "run [file]", Short: "run it", Example: "  tool run x", Aliases: []string{"go"}, Run: func(*Command, []string) {}}
		root.PersistentFlags().BoolP("verbose", "v", false, "talk more")
		sub.Flags().StringP("out", "o", "-", "output")
		sub.Flags().Int("n", 3, "count")
		root.AddCommand(sub)
		if mutate != nil {
			mutate(root, sub)
		}
		return root
	}
}

func helpOf(t *testing.T, root *Command, args ...string) string {
	t.Helper()
	var b bytes.Buffer
	root.SetOut(&b)
	root.SetErr(&b)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestGenerateThenVerify(t *testing.T) {
	p, err := GeneratePrebuilt(treeFor(nil))
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, e := range p.Commands {
		paths[e.Path] = true
		if e.Sig == 0 || e.Help == "" || e.Usage == "" {
			t.Errorf("empty entry %+v", e)
		}
	}
	for _, want := range []string{"tool", "tool run", "tool help", "tool completion"} {
		if !paths[want] {
			t.Errorf("no entry for %q in %v", want, paths)
		}
	}
	if err := VerifyPrebuilt(p, treeFor(nil)); err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedPlansDescribeTheFlagSets(t *testing.T) {
	p, err := GeneratePrebuilt(treeFor(nil))
	if err != nil {
		t.Fatal(err)
	}
	find := func(set, first string) *FlagPlan {
		for i := range p.Plans {
			if p.Plans[i].Set == set && p.Plans[i].First == first {
				return &p.Plans[i]
			}
		}
		return nil
	}
	if e := find("tool", "verbose"); e == nil || e.Cap != 1 {
		t.Errorf("the root's persistent set: %+v in %+v", e, p.Plans)
	}
	// The root's local set holds the merged "verbose" and its own help flag; it
	// is keyed by the first flag it creates itself.
	if e := find("tool", "help"); e == nil || e.Cap != 3 {
		t.Errorf("the root's local set: %+v in %+v", e, p.Plans)
	}
	// out, n and help are the set's own flags; the root's persistent flag is
	// merged by pointer and is not one the set creates itself.
	if e := find("run", "out"); e == nil || e.Cap < 3 {
		t.Errorf("run's set: %+v in %+v", e, p.Plans)
	}
	for i := 1; i < len(p.Plans); i++ {
		a, b := p.Plans[i-1], p.Plans[i]
		if a.Set > b.Set || (a.Set == b.Set && a.First >= b.First) {
			t.Errorf("plans are not sorted and unique at %d: %+v, %+v", i, a, b)
		}
	}
	// A plan that no longer fits the tree is reported as stale.
	stale := *p
	stale.Plans = append([]FlagPlan(nil), p.Plans...)
	stale.Plans[0].Cap++
	if err := VerifyPrebuilt(&stale, treeFor(nil)); err == nil || !strings.Contains(err.Error(), "flag plans differ") {
		t.Fatalf("a stale plan: %v", err)
	}
	// Tables of hamadryad v0.7.0 hold no plans: stale, and the error says how to fix it.
	if err := VerifyPrebuilt(&Prebuilt{Format: p.Format, Commands: p.Commands}, treeFor(nil)); err == nil || !strings.Contains(err.Error(), "regenerate with `hamadryad gen`") {
		t.Fatalf("tables without plans against a tree that has some: %v", err)
	}
	// A tree with another flag has other plans.
	more := treeFor(func(_, sub *Command) { sub.Flags().Bool("extra", false, "x") })
	if err := VerifyPrebuilt(p, more); err == nil {
		t.Fatal("plans of a tree with fewer flags verified")
	}
}

func TestRegisterPrebuiltInstallsAndRemovesPlans(t *testing.T) {
	p, _ := GeneratePrebuilt(treeFor(nil))
	build := func() { _ = treeFor(nil)() }
	RegisterPrebuilt(nil)
	without := testing.AllocsPerRun(50, build)
	RegisterPrebuilt(p)
	with := testing.AllocsPerRun(50, build)
	RegisterPrebuilt(nil)
	if again := testing.AllocsPerRun(50, build); with >= without || again != without {
		t.Fatalf("allocations without plans %.0f, with %.0f, after removing them %.0f", without, with, again)
	}
}

func TestVerifyReportsEveryKindOfDifference(t *testing.T) {
	p, _ := GeneratePrebuilt(treeFor(nil))
	changed := treeFor(func(_, sub *Command) { sub.Short = "run it differently" })
	err := VerifyPrebuilt(p, changed)
	if err == nil || !strings.Contains(err.Error(), `"tool run"`) || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("a changed Short must be reported against tool run: %v", err)
	}
	// A table with an entry the tree lacks, and a tree with a command the table lacks.
	q := &Prebuilt{Format: p.Format, Commands: append([]PrebuiltCommand{{Path: "tool ghost"}}, p.Commands[1:]...)}
	err = VerifyPrebuilt(q, treeFor(nil))
	if err == nil || !strings.Contains(err.Error(), "missing from the tables") || !strings.Contains(err.Error(), "not in the tree") {
		t.Fatalf("missing and extra entries must both be reported: %v", err)
	}
	r := &Prebuilt{Format: p.Format, Commands: append([]PrebuiltCommand(nil), p.Commands...)}
	r.Commands[0].Help += "x"
	if err := VerifyPrebuilt(r, treeFor(nil)); err == nil || !strings.Contains(err.Error(), "help differs") {
		t.Fatalf("help text drift: %v", err)
	}
	r.Commands[0].Help = p.Commands[0].Help
	r.Commands[0].Usage += "x"
	if err := VerifyPrebuilt(r, treeFor(nil)); err == nil || !strings.Contains(err.Error(), "usage differs") {
		t.Fatalf("usage text drift: %v", err)
	}
	if err := VerifyPrebuilt(nil, treeFor(nil)); err == nil {
		t.Fatal("nil tables verified")
	}
	if err := VerifyPrebuilt(&Prebuilt{Format: 99}, treeFor(nil)); err == nil || !strings.Contains(err.Error(), "format 99") {
		t.Fatalf("a foreign format: %v", err)
	}
}

// The tables are used when they still describe the command, and only then.
func TestTablesAreUsedOnlyWhileTheSignatureHolds(t *testing.T) {
	p, _ := GeneratePrebuilt(treeFor(nil))
	// Plant a marker in the stored help: it appears in the output exactly when
	// the table is consulted.
	marked := &Prebuilt{Format: p.Format, Commands: append([]PrebuiltCommand(nil), p.Commands...)}
	for i := range marked.Commands {
		marked.Commands[i].Help = "TABLE\n" + marked.Commands[i].Help
		marked.Commands[i].Usage = "TABLE\n" + marked.Commands[i].Usage
	}
	RegisterPrebuilt(marked)
	defer RegisterPrebuilt(nil)

	if got := helpOf(t, treeFor(nil)(), "run", "--help"); !strings.HasPrefix(got, "TABLE\n") {
		t.Fatalf("fresh tables were not used: %q", got)
	}
	if got := helpOf(t, treeFor(nil)(), "--help"); !strings.HasPrefix(got, "TABLE\n") {
		t.Fatalf("root help did not use the tables: %q", got)
	}
	// The usage function reads the tables too.
	if got := treeFor(nil)().UsageString(); strings.HasPrefix(got, "TABLE") {
		t.Fatalf("usage before the help flag exists must not match: %q", got)
	}

	stale := map[string]func(root, sub *Command){
		"short":   func(_, s *Command) { s.Short = "other" },
		"long":    func(r, _ *Command) { r.Long = "other long" },
		"example": func(_, s *Command) { s.Example = "other" },
		"alias":   func(_, s *Command) { s.Aliases = []string{"go", "x"} },
		"use":     func(_, s *Command) { s.Use = "run [other]" },
		"hidden":  func(_, s *Command) { s.Hidden = true },
		"flag":    func(_, s *Command) { s.Flags().String("extra", "", "x") },
		"default": func(_, s *Command) { s.Flags().Lookup("n").DefValue = "4" },
		"usage":   func(_, s *Command) { s.Flags().Lookup("n").Usage = "count!" },
		"persist": func(r, _ *Command) { r.PersistentFlags().Lookup("verbose").Usage = "x" },
		"hide":    func(_, s *Command) { s.Flags().Lookup("n").Hidden = true },
		"dep":     func(_, s *Command) { s.Flags().Lookup("n").Deprecated = "no" },
		"group": func(r, s *Command) {
			r.AddGroup(&Group{ID: "g", Title: "Group:"})
			s.GroupID = "g"
		},
		"child": func(r, _ *Command) { r.AddCommand(&Command{Use: "new", Short: "n", Run: func(*Command, []string) {}}) },
	}
	for name, mutate := range stale {
		t.Run(name, func(t *testing.T) {
			got := helpOf(t, treeFor(mutate)(), "--help")
			gotSub := helpOf(t, treeFor(mutate)(), "run", "--help")
			if strings.HasPrefix(got, "TABLE") && strings.HasPrefix(gotSub, "TABLE") {
				t.Fatalf("a changed tree still used the tables")
			}
		})
	}

	// Custom templates and functions never reach the tables.
	custom := treeFor(func(r, _ *Command) { r.SetHelpTemplate("CUSTOM {{.Name}}\n") })()
	if got := helpOf(t, custom, "--help"); got != "CUSTOM tool\n" {
		t.Fatalf("custom help template: %q", got)
	}
}

func TestOnlyOneRecordingAtATime(t *testing.T) {
	r := &recording{}
	recorder.Store(r)
	defer recorder.Store(nil)
	if _, err := GeneratePrebuilt(treeFor(nil)); err != errRecording {
		t.Fatalf("overlapping generation: %v", err)
	}
}

func TestRegisterRefusesAForeignFormat(t *testing.T) {
	defer RegisterPrebuilt(nil)
	RegisterPrebuilt(&Prebuilt{Format: PrebuiltFormat + 1})
	if RegisteredPrebuilt() != nil {
		t.Fatal("a foreign format was registered")
	}
	p := &Prebuilt{Format: PrebuiltFormat}
	RegisterPrebuilt(p)
	if RegisteredPrebuilt() != p {
		t.Fatal("the current format was not registered")
	}
	RegisterPrebuilt(nil)
	if RegisteredPrebuilt() != nil {
		t.Fatal("nil did not clear")
	}
}

func TestSigHashDelimitsStrings(t *testing.T) {
	var a, b sigHash = fnvOffset, fnvOffset
	a.str("ab")
	a.str("c")
	b.str("a")
	b.str("bc")
	if a == b {
		t.Fatal("string boundaries are not part of the hash")
	}
	var x, y sigHash = fnvOffset, fnvOffset
	x.flag(true)
	y.flag(false)
	if x == y {
		t.Fatal("flag ignores its value")
	}
}

func TestCommandsWithoutDefaultRenderingGetNoEntry(t *testing.T) {
	p, err := GeneratePrebuilt(treeFor(func(r, _ *Command) { r.SetHelpFunc(func(*Command, []string) {}) }))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range p.Commands {
		if e.Path == "tool" {
			t.Fatalf("a custom help func got an entry: %+v", e)
		}
	}
}

// A command that already ran --help renders its usage from the tables too.
func TestUsageReadsTheTablesOnceHelpExists(t *testing.T) {
	p, _ := GeneratePrebuilt(treeFor(nil))
	marked := &Prebuilt{Format: p.Format, Commands: append([]PrebuiltCommand(nil), p.Commands...)}
	for i := range marked.Commands {
		marked.Commands[i].Usage = "TABLE\n" + marked.Commands[i].Usage
	}
	RegisterPrebuilt(marked)
	defer RegisterPrebuilt(nil)
	root := treeFor(nil)()
	helpOf(t, root, "run", "--help")
	sub := findPath(root, []string{"run"})
	if got := sub.UsageString(); !strings.HasPrefix(got, "TABLE\n") {
		t.Fatalf("usage did not use the tables: %q", got)
	}
}

// brokenHelp makes `--help` fail to parse on the command it is applied to: a
// string flag named help needs a value.
func brokenHelp(c *Command) { c.Flags().String("help", "", "not a bool") }

func TestGenerateReportsAnExecutionFailure(t *testing.T) {
	// The probe run fails.
	if _, err := GeneratePrebuilt(func() *Command { r := treeFor(nil)(); brokenHelp(r); return r }); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("a probe that cannot run: %v", err)
	}
	// Only the probe fails: the trees built after it would run.
	first := true
	probeOnly := func() *Command {
		r := treeFor(nil)()
		if first {
			brokenHelp(r)
			first = false
		}
		return r
	}
	if _, err := GeneratePrebuilt(probeOnly); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("a probe that fails alone: %v", err)
	}
	// A later tree fails while the probe was fine.
	calls := 0
	later := func() *Command {
		calls++
		r := treeFor(nil)()
		if calls > 1 {
			brokenHelp(r)
		}
		return r
	}
	if _, err := GeneratePrebuilt(later); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("a tree that stops running: %v", err)
	}
	// Verify reports the failure of its live generation.
	if err := VerifyPrebuilt(&Prebuilt{Format: PrebuiltFormat}, func() *Command { r := treeFor(nil)(); brokenHelp(r); return r }); err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("verify over a broken tree: %v", err)
	}
	// The recording is released after a failure.
	if _, err := GeneratePrebuilt(treeFor(nil)); err != nil {
		t.Fatalf("recording left on: %v", err)
	}
}

func TestGenerateRefusesANondeterministicTree(t *testing.T) {
	calls := 0
	tree := func() *Command {
		calls++
		root := &Command{Use: "tool", Short: "t"}
		a := &Command{Use: "a", Short: "a", Run: func(*Command, []string) {}}
		// Every tree has the nested commands but the fifth, the one built for the
		// deepest path: its middle command is gone, so the walk meets a missing
		// command with a command still to find below it.
		if calls != 5 {
			b := &Command{Use: "b", Short: "b", Run: func(*Command, []string) {}}
			b.AddCommand(&Command{Use: "c", Short: "c", Run: func(*Command, []string) {}})
			a.AddCommand(b)
		}
		root.AddCommand(a)
		return root
	}
	if _, err := GeneratePrebuilt(tree); err == nil || !strings.Contains(err.Error(), "deterministic") {
		t.Fatalf("%v", err)
	}
}

// unstableType is a flag value whose Type changes on every call, so the
// signature of a command that carries it differs from one render to the next.
type unstableType struct{ n *int }

func (unstableType) String() string   { return "" }
func (unstableType) Set(string) error { return nil }
func (u unstableType) Type() string   { *u.n++; return "t" + strconv.Itoa(*u.n) }

func TestGenerateReportsAFailingRender(t *testing.T) {
	oldHelp, oldUsage := renderHelp, renderUsage
	defer func() { renderHelp, renderUsage = oldHelp, oldUsage }()
	boom := errors.New("boom")
	renderHelp = func(io.Writer, interface{}) error { return boom }
	if _, err := GeneratePrebuilt(treeFor(nil)); !errors.Is(err, boom) {
		t.Fatalf("help render: %v", err)
	}
	renderHelp = oldHelp
	renderUsage = func(io.Writer, interface{}) error { return boom }
	if _, err := GeneratePrebuilt(treeFor(nil)); !errors.Is(err, boom) {
		t.Fatalf("usage render: %v", err)
	}
}

// Tables are never made from a command whose signature moves while it renders.
func TestGenerateRefusesAnUnstableSignature(t *testing.T) {
	n := 0
	tree := treeFor(func(_, sub *Command) { sub.Flags().Var(unstableType{&n}, "u", "unstable") })
	if p, err := GeneratePrebuilt(tree); err == nil || !strings.Contains(err.Error(), "changed while") {
		t.Fatalf("%v (%v)", err, p)
	}
}
