package oracle

// Differential suite for the cobra core: the same command tree, described
// once as data, is built with upstream spf13/cobra (the oracle, verbatim) and
// with hamadryad/cobra, driven with the same argv, and everything observable
// is compared: stdout, stderr, the error returned, the command that ran and
// the order of every hook with the args and flag values it saw.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	oflag "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/cobra"
	uflag "github.com/spf13/pflag"
)

type cflag struct {
	kind     string // string, bool, int, count
	name     string
	short    string
	def      string
	required bool

	deprecated string // MarkDeprecated message
	hidden     bool   // MarkHidden
	noOpt      string // NoOptDefVal
}

type cspec struct {
	use        string
	aliases    []string
	short      string
	long       string
	example    string
	version    string
	deprecated string
	args       string // "", none, arbitrary, min1, max1, exact1, range13, valid, exactvalid, matchall
	validArgs  []string
	flags      []cflag
	pflags     []cflag
	mutex      [][]string
	together   [][]string
	oneReq     [][]string
	subs       []*cspec

	hooks string // hooks that exist: P p R o O (Persistent pre, pre, run, post, Persistent post)
	fail  string // hooks that exist in their E form and fail
	efunc string // hooks that exist in their E form and succeed
	runE  bool   // Run is a RunE returning nil

	displayName  string
	suggestFor   []string
	custom       []string // customisations by name, see applyCustoms
	readIn       bool     // the Run hook reads standard input
	groupID      string   // GroupID given to this command once added
	noCompletion bool     // CompletionOptions.DisableDefaultCmd
	execFrom     string   // run ExecuteC on this first-level sub command, not on the root
	comp         []string // completion set-up by name, applied once the flags exist, see applyComp

	silenceUsage, silenceErrors, traverse, hidden, noFlagParse bool
	noFlagsInUse, noSuggestions, whitelistUnknown              bool
	flagErrFunc, groups                                        bool
}

type coutcome struct {
	stdout, stderr, err, ran, log string
}

func (o coutcome) String() string {
	return fmt.Sprintf("ran=%q err=%q\nlog:\n%s\nstdout:\n%s\nstderr:\n%s", o.ran, o.err, o.log, o.stdout, o.stderr)
}

var hookLetters = []struct{ letter, label string }{
	{"P", "PersistentPreRun"}, {"p", "PreRun"}, {"R", "Run"}, {"o", "PostRun"}, {"O", "PersistentPostRun"},
}

// hookMode says whether the hook exists, whether it is the E (error
// returning) form, and whether it fails.
func hookMode(s *cspec, letter string) (exists, eform, bad bool) {
	bad = strings.Contains(s.fail, letter)
	eform = bad || strings.Contains(s.efunc, letter)
	exists = eform || strings.Contains(s.hooks, letter)
	return
}

// ---- upstream ----

func ubuild(s *cspec, log *strings.Builder) *upstream.Command {
	c := &upstream.Command{
		Use: s.use, Aliases: s.aliases, Short: s.short, Long: s.long, Example: s.example,
		Version: s.version, Deprecated: s.deprecated, ValidArgs: s.validArgs,
		SilenceUsage: s.silenceUsage, SilenceErrors: s.silenceErrors,
		TraverseChildren: s.traverse, Hidden: s.hidden, DisableFlagParsing: s.noFlagParse,
		DisableFlagsInUseLine: s.noFlagsInUse, DisableSuggestions: s.noSuggestions,
	}
	c.FParseErrWhitelist.UnknownFlags = s.whitelistUnknown
	c.SuggestFor = s.suggestFor
	if s.displayName != "" {
		c.Annotations = map[string]string{upstream.CommandDisplayNameAnnotation: s.displayName}
	}
	c.CompletionOptions.DisableDefaultCmd = s.noCompletion
	uapplyCustoms(c, s.custom)
	switch s.args {
	case "none":
		c.Args = upstream.NoArgs
	case "arbitrary":
		c.Args = upstream.ArbitraryArgs
	case "min1":
		c.Args = upstream.MinimumNArgs(1)
	case "max1":
		c.Args = upstream.MaximumNArgs(1)
	case "exact1":
		c.Args = upstream.ExactArgs(1)
	case "range13":
		c.Args = upstream.RangeArgs(1, 3)
	case "valid":
		c.Args = upstream.OnlyValidArgs
	case "exactvalid":
		c.Args = upstream.ExactValidArgs(1)
	case "matchall":
		c.Args = upstream.MatchAll(upstream.MinimumNArgs(1), upstream.MaximumNArgs(2))
	}
	for _, f := range s.flags {
		uaddFlag(c, c.Flags(), f, false)
	}
	for _, f := range s.pflags {
		uaddFlag(c, c.PersistentFlags(), f, true)
	}
	for _, g := range s.mutex {
		c.MarkFlagsMutuallyExclusive(g...)
	}
	for _, g := range s.together {
		c.MarkFlagsRequiredTogether(g...)
	}
	for _, g := range s.oneReq {
		c.MarkFlagsOneRequired(g...)
	}
	uapplyComp(c, s.comp)
	if s.flagErrFunc {
		c.SetFlagErrorFunc(func(cmd *upstream.Command, err error) error {
			return fmt.Errorf("custom flag error from %s: %w", cmd.Name(), err)
		})
	}
	name := c.Name()
	for _, h := range hookLetters {
		exists, fails, bad := hookMode(s, h.letter)
		if !exists {
			continue
		}
		label := h.label
		f := func(cmd *upstream.Command, args []string) {
			fmt.Fprintf(log, "%s.%s args=%q flags=%s called=%q ctx=%v\n", name, label, args, udump(cmd.Flags()), cmd.CalledAs(), cmd.Context() != nil)
			if s.readIn && label == "Run" {
				b, _ := io.ReadAll(cmd.InOrStdin())
				fmt.Fprintf(log, "stdin=%q\n", b)
			}
		}
		fe := func(cmd *upstream.Command, args []string) error {
			f(cmd, args)
			if bad {
				return errors.New("boom " + label)
			}
			return nil
		}
		switch h.letter {
		case "P":
			if fails {
				c.PersistentPreRunE = fe
			} else {
				c.PersistentPreRun = f
			}
		case "p":
			if fails {
				c.PreRunE = fe
			} else {
				c.PreRun = f
			}
		case "R":
			if fails {
				c.RunE = fe
			} else {
				c.Run = f
			}
		case "o":
			if fails {
				c.PostRunE = fe
			} else {
				c.PostRun = f
			}
		case "O":
			if fails {
				c.PersistentPostRunE = fe
			} else {
				c.PersistentPostRun = f
			}
		}
	}
	if s.runE && c.Run == nil && c.RunE == nil {
		c.RunE = func(cmd *upstream.Command, args []string) error {
			fmt.Fprintf(log, "%s.RunE args=%q flags=%s\n", name, args, udump(cmd.Flags()))
			return nil
		}
	}
	if s.groups {
		c.AddGroup(&upstream.Group{ID: "g1", Title: "First group:"}, &upstream.Group{ID: "g2", Title: "Second group:"})
	}
	for i, sub := range s.subs {
		sc := ubuild(sub, log)
		if s.groups {
			sc.GroupID = []string{"g1", "g2", ""}[i%3]
		}
		if sub.groupID != "" {
			sc.GroupID = sub.groupID
		}
		c.AddCommand(sc)
	}
	return c
}

func uaddFlag(c *upstream.Command, fs *uflag.FlagSet, f cflag, persistent bool) {
	switch f.kind {
	case "string":
		fs.StringP(f.name, f.short, f.def, "a string flag")
	case "bool":
		fs.BoolP(f.name, f.short, f.def == "true", "a bool flag")
	case "int":
		n := 0
		fmt.Sscan(f.def, &n)
		fs.IntP(f.name, f.short, n, "an int flag")
	case "count":
		fs.CountP(f.name, f.short, "a count flag")
	}
	if f.noOpt != "" {
		fs.Lookup(f.name).NoOptDefVal = f.noOpt
	}
	if f.deprecated != "" {
		_ = fs.MarkDeprecated(f.name, f.deprecated)
	}
	if f.hidden {
		_ = fs.MarkHidden(f.name)
	}
	if f.required {
		if persistent {
			_ = c.MarkPersistentFlagRequired(f.name)
		} else {
			_ = c.MarkFlagRequired(f.name)
		}
	}
}

func udump(fs *uflag.FlagSet) string {
	var b strings.Builder
	fs.VisitAll(func(f *uflag.Flag) {
		fmt.Fprintf(&b, "%s=%s(%v) ", f.Name, f.Value.String(), f.Changed)
	})
	return b.String()
}

func urun(s *cspec, argv []string) (o coutcome) {
	var log strings.Builder
	root := ubuild(s, &log)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	// A copy: completion rewrites its argument slice in place, and the other
	// package would then run on the rewritten arguments.
	root.SetArgs(append([]string{}, argv...))
	var cmd *upstream.Command
	var err error
	from := root
	for _, sub := range root.Commands() {
		if s.execFrom != "" && sub.Name() == s.execFrom {
			from = sub
		}
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("PANIC: %v", r)
			}
		}()
		cmd, err = from.ExecuteC()
	}()
	o = coutcome{stdout: out.String(), stderr: errb.String(), log: log.String()}
	if err != nil {
		o.err = err.Error()
	}
	if cmd != nil {
		o.ran = cmd.CommandPath()
	}
	return o
}

// ---- ours ----

func obuild(s *cspec, log *strings.Builder) *ours.Command {
	c := &ours.Command{
		Use: s.use, Aliases: s.aliases, Short: s.short, Long: s.long, Example: s.example,
		Version: s.version, Deprecated: s.deprecated, ValidArgs: s.validArgs,
		SilenceUsage: s.silenceUsage, SilenceErrors: s.silenceErrors,
		TraverseChildren: s.traverse, Hidden: s.hidden, DisableFlagParsing: s.noFlagParse,
		DisableFlagsInUseLine: s.noFlagsInUse, DisableSuggestions: s.noSuggestions,
	}
	c.FParseErrWhitelist.UnknownFlags = s.whitelistUnknown
	c.SuggestFor = s.suggestFor
	if s.displayName != "" {
		c.Annotations = map[string]string{ours.CommandDisplayNameAnnotation: s.displayName}
	}
	c.CompletionOptions.DisableDefaultCmd = s.noCompletion
	oapplyCustoms(c, s.custom)
	switch s.args {
	case "none":
		c.Args = ours.NoArgs
	case "arbitrary":
		c.Args = ours.ArbitraryArgs
	case "min1":
		c.Args = ours.MinimumNArgs(1)
	case "max1":
		c.Args = ours.MaximumNArgs(1)
	case "exact1":
		c.Args = ours.ExactArgs(1)
	case "range13":
		c.Args = ours.RangeArgs(1, 3)
	case "valid":
		c.Args = ours.OnlyValidArgs
	case "exactvalid":
		c.Args = ours.ExactValidArgs(1)
	case "matchall":
		c.Args = ours.MatchAll(ours.MinimumNArgs(1), ours.MaximumNArgs(2))
	}
	for _, f := range s.flags {
		oaddFlag(c, c.Flags(), f, false)
	}
	for _, f := range s.pflags {
		oaddFlag(c, c.PersistentFlags(), f, true)
	}
	for _, g := range s.mutex {
		c.MarkFlagsMutuallyExclusive(g...)
	}
	for _, g := range s.together {
		c.MarkFlagsRequiredTogether(g...)
	}
	for _, g := range s.oneReq {
		c.MarkFlagsOneRequired(g...)
	}
	oapplyComp(c, s.comp)
	if s.flagErrFunc {
		c.SetFlagErrorFunc(func(cmd *ours.Command, err error) error {
			return fmt.Errorf("custom flag error from %s: %w", cmd.Name(), err)
		})
	}
	name := c.Name()
	for _, h := range hookLetters {
		exists, fails, bad := hookMode(s, h.letter)
		if !exists {
			continue
		}
		label := h.label
		f := func(cmd *ours.Command, args []string) {
			fmt.Fprintf(log, "%s.%s args=%q flags=%s called=%q ctx=%v\n", name, label, args, odump(cmd.Flags()), cmd.CalledAs(), cmd.Context() != nil)
			if s.readIn && label == "Run" {
				b, _ := io.ReadAll(cmd.InOrStdin())
				fmt.Fprintf(log, "stdin=%q\n", b)
			}
		}
		fe := func(cmd *ours.Command, args []string) error {
			f(cmd, args)
			if bad {
				return errors.New("boom " + label)
			}
			return nil
		}
		switch h.letter {
		case "P":
			if fails {
				c.PersistentPreRunE = fe
			} else {
				c.PersistentPreRun = f
			}
		case "p":
			if fails {
				c.PreRunE = fe
			} else {
				c.PreRun = f
			}
		case "R":
			if fails {
				c.RunE = fe
			} else {
				c.Run = f
			}
		case "o":
			if fails {
				c.PostRunE = fe
			} else {
				c.PostRun = f
			}
		case "O":
			if fails {
				c.PersistentPostRunE = fe
			} else {
				c.PersistentPostRun = f
			}
		}
	}
	if s.runE && c.Run == nil && c.RunE == nil {
		c.RunE = func(cmd *ours.Command, args []string) error {
			fmt.Fprintf(log, "%s.RunE args=%q flags=%s\n", name, args, odump(cmd.Flags()))
			return nil
		}
	}
	if s.groups {
		c.AddGroup(&ours.Group{ID: "g1", Title: "First group:"}, &ours.Group{ID: "g2", Title: "Second group:"})
	}
	for i, sub := range s.subs {
		sc := obuild(sub, log)
		if s.groups {
			sc.GroupID = []string{"g1", "g2", ""}[i%3]
		}
		if sub.groupID != "" {
			sc.GroupID = sub.groupID
		}
		c.AddCommand(sc)
	}
	return c
}

func oaddFlag(c *ours.Command, fs *oflag.FlagSet, f cflag, persistent bool) {
	switch f.kind {
	case "string":
		fs.StringP(f.name, f.short, f.def, "a string flag")
	case "bool":
		fs.BoolP(f.name, f.short, f.def == "true", "a bool flag")
	case "int":
		n := 0
		fmt.Sscan(f.def, &n)
		fs.IntP(f.name, f.short, n, "an int flag")
	case "count":
		fs.CountP(f.name, f.short, "a count flag")
	}
	if f.noOpt != "" {
		fs.Lookup(f.name).NoOptDefVal = f.noOpt
	}
	if f.deprecated != "" {
		_ = fs.MarkDeprecated(f.name, f.deprecated)
	}
	if f.hidden {
		_ = fs.MarkHidden(f.name)
	}
	if f.required {
		if persistent {
			_ = c.MarkPersistentFlagRequired(f.name)
		} else {
			_ = c.MarkFlagRequired(f.name)
		}
	}
}

func odump(fs *oflag.FlagSet) string {
	var b strings.Builder
	fs.VisitAll(func(f *oflag.Flag) {
		fmt.Fprintf(&b, "%s=%s(%v) ", f.Name, f.Value.String(), f.Changed)
	})
	return b.String()
}

func orun(s *cspec, argv []string) (o coutcome) {
	var log strings.Builder
	root := obuild(s, &log)
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetArgs(append([]string{}, argv...))
	var cmd *ours.Command
	var err error
	from := root
	for _, sub := range root.Commands() {
		if s.execFrom != "" && sub.Name() == s.execFrom {
			from = sub
		}
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("PANIC: %v", r)
			}
		}()
		cmd, err = from.ExecuteC()
	}()
	o = coutcome{stdout: out.String(), stderr: errb.String(), log: log.String()}
	if err != nil {
		o.err = err.Error()
	}
	if cmd != nil {
		o.ran = cmd.CommandPath()
	}
	return o
}

// ---- trees ----

func str(name, short string) cflag      { return cflag{kind: "string", name: name, short: short} }
func boo(name, short string) cflag      { return cflag{kind: "bool", name: name, short: short} }
func num(name, short string) cflag      { return cflag{kind: "int", name: name, short: short, def: "7"} }
func cnt(name, short string) cflag      { return cflag{kind: "count", name: name, short: short} }
func req(f cflag) cflag                 { f.required = true; return f }
func argv(a ...string) []string         { return a }
func cmds(c ...*cspec) []*cspec         { return c }
func groupsOf(g ...[]string) [][]string { return g }

func appTree() *cspec {
	return &cspec{
		use: "app", short: "the app", long: "The app does things.\nOn two lines.", version: "1.2.3",
		hooks:  "PpRoO",
		pflags: []cflag{boo("verbose", "v"), str("name", "n"), cnt("level", "l")},
		flags:  []cflag{str("rootlocal", "r")},
		subs: cmds(
			&cspec{use: "serve [port]", aliases: []string{"s", "srv"}, short: "serve it", example: "app serve 80",
				hooks: "PpRoO", args: "max1", flags: []cflag{num("port", "p"), boo("tls", "")}},
			&cspec{use: "get RESOURCE", short: "get things", args: "min1", hooks: "pR",
				subs: cmds(
					&cspec{use: "pods", aliases: []string{"po"}, hooks: "R", short: "pods", args: "arbitrary"},
					&cspec{use: "nodes", hooks: "RO", short: "nodes", flags: []cflag{str("selector", "s")}},
				)},
			&cspec{use: "old", short: "old one", deprecated: "use serve", hooks: "R"},
			&cspec{use: "secret", short: "hidden", hidden: true, hooks: "R"},
			&cspec{use: "fail", short: "fails", fail: "R", hooks: "O"},
			&cspec{use: "failpre", short: "fails early", fail: "p", hooks: "RoO"},
			&cspec{use: "failpersistent", short: "fails persistent", fail: "P", hooks: "RoO"},
			&cspec{use: "needs", short: "required flags", hooks: "R", flags: []cflag{req(str("target", "t")), str("opt", "")}},
			&cspec{use: "exclusive", short: "mutex", hooks: "R", flags: []cflag{str("a", ""), str("b", ""), str("c", "")},
				mutex: groupsOf([]string{"a", "b"}), together: groupsOf([]string{"b", "c"})},
			&cspec{use: "onereq", short: "one required", hooks: "R", flags: []cflag{str("x", ""), str("y", "")}, oneReq: groupsOf([]string{"x", "y"})},
			&cspec{use: "raw", short: "no flag parsing", hooks: "R", noFlagParse: true},
			&cspec{use: "loose", short: "unknown flags ok", hooks: "R", whitelistUnknown: true, flags: []cflag{str("k", "")}},
			&cspec{use: "valid", short: "valid args", hooks: "R", args: "valid", validArgs: []string{"alpha", "beta\tthe second", "gamma"}},
			&cspec{use: "exactvalid", short: "exact valid", hooks: "R", args: "exactvalid", validArgs: []string{"alpha", "beta"}},
			&cspec{use: "none", short: "no args", hooks: "R", args: "none"},
			&cspec{use: "range", short: "range args", hooks: "R", args: "range13"},
			&cspec{use: "matchall", short: "matchall args", hooks: "R", args: "matchall"},
			&cspec{use: "exact", short: "exact1", hooks: "R", args: "exact1"},
			&cspec{use: "noop", short: "no run function"},
		),
	}
}

var cscenarios = []struct {
	name string
	tree func() *cspec
	argv [][]string
}{
	{"app", appTree, [][]string{
		argv(), argv("serve"), argv("serve", "80"), argv("serve", "80", "81"), argv("s", "--port", "9"), argv("srv", "-p9", "--tls"),
		argv("--verbose", "serve"), argv("serve", "-v", "--name", "x"), argv("-vvv", "serve"), argv("-lll", "serve"),
		argv("--name=a", "serve", "--name=b"), argv("serve", "--nosuch"), argv("--nosuch", "serve"), argv("serve", "-z"),
		argv("serve", "--port"), argv("serve", "--port", "abc"), argv("serve", "--tls=maybe"),
		argv("get"), argv("get", "pods"), argv("get", "po", "x", "y"), argv("get", "nodes", "--selector", "a"), argv("get", "foo"),
		argv("get", "pods", "--", "-x", "y"), argv("get", "--", "pods"), argv("--", "get"), argv("serve", "--", "80"),
		argv("old"), argv("secret"), argv("fail"), argv("failpre"), argv("failpersistent"),
		argv("needs"), argv("needs", "--target", "x"), argv("needs", "-t", "x", "--opt", "y"), argv("needs", "--target"),
		argv("exclusive", "--a", "1"), argv("exclusive", "--a", "1", "--b", "2"), argv("exclusive", "--b", "1"), argv("exclusive", "--b", "1", "--c", "2"), argv("exclusive", "--c", "2"),
		argv("onereq"), argv("onereq", "--x", "1"),
		argv("raw", "--anything", "-x", "y"), argv("raw"),
		argv("loose", "--unknown", "--k", "v", "pos"), argv("loose", "--unknown=1"), argv("loose", "-q", "pos"),
		argv("valid", "alpha"), argv("valid", "beta"), argv("valid", "delta"), argv("valid", "alpa"), argv("valid"),
		argv("exactvalid", "alpha"), argv("exactvalid", "alpha", "beta"), argv("exactvalid", "zzz"), argv("exactvalid"),
		argv("none"), argv("none", "x"), argv("range"), argv("range", "a"), argv("range", "a", "b", "c", "d"),
		argv("matchall"), argv("matchall", "a", "b", "c"), argv("matchall", "a"), argv("exact"), argv("exact", "a"), argv("exact", "a", "b"),
		argv("noop"), argv("noop", "x"),
		argv("SERVEE"), argv("Serve"), argv("GAT"), argv("servee"), argv("sevre"), argv("gat"), argv("zzzzzz"), argv("x"),
		argv("--help"), argv("-h"), argv("serve", "--help"), argv("get", "pods", "-h"), argv("help"), argv("help", "serve"), argv("help", "get", "pods"), argv("help", "nosuch"),
		argv("--version"), argv("-v"), argv("serve", "--version"), argv("--version", "--help"),
		argv("completion"), argv("completion", "bash"), argv("completion", "zsh"), argv("completion", "fish"), argv("completion", "powershell"),
		argv("completion", "bash", "--no-descriptions"), argv("completion", "nosuch"),
		argv("__complete", ""), argv("__complete", "s"), argv("__complete", "serve", ""), argv("__complete", "serve", "--"), argv("__complete", "get", "p"),
		argv("__complete", "valid", ""), argv("__complete", "valid", "al"), argv("__complete", "--ver"), argv("__complete", "serve", "--port", ""),
		argv("__completeNoDesc", ""), argv("__complete", "get", "pods", ""), argv("__complete", "nosuch", ""),
		argv("__complete", "help", "nosuch", ""), argv("__complete", "help", "serve", ""), argv("__complete", "help", ""),
		argv("__complete", "help", "get", ""),
	}},
	{"silent", func() *cspec {
		t := appTree()
		t.silenceUsage, t.silenceErrors = true, true
		return t
	}, [][]string{argv("serve", "--nosuch"), argv("fail"), argv("zzz"), argv("needs"), argv("none", "x")}},
	{"silenceusage", func() *cspec {
		t := appTree()
		t.silenceUsage = true
		return t
	}, [][]string{argv("serve", "--nosuch"), argv("fail"), argv("zzz"), argv("needs"), argv("none", "x"), argv("failpre"), argv("failpersistent")}},
	{"flagerrfunc", func() *cspec {
		t := appTree()
		t.flagErrFunc = true
		t.silenceUsage = true
		return t
	}, [][]string{argv("serve", "--nosuch"), argv("serve", "--port", "x"), argv("--nosuch"), argv("serve", "--port")}},
	{"nosuggest", func() *cspec {
		t := appTree()
		t.noSuggestions = true
		t.noFlagsInUse = true
		return t
	}, [][]string{argv("servee"), argv("valid", "alpa"), argv("serve", "--help"), argv("--help")}},
	{"traverse", func() *cspec {
		t := appTree()
		t.traverse = true
		return t
	}, [][]string{argv("--name", "x", "serve", "80"), argv("-v", "get", "pods"), argv("--name", "x", "--nosuch", "serve"), argv("--verbose", "serve", "--port", "3"), argv("--name"), argv("--level", "serve")}},
	{"groups", func() *cspec {
		t := appTree()
		t.groups = true
		return t
	}, [][]string{argv(), argv("--help"), argv("help")}},
	{"leaf", func() *cspec {
		return &cspec{use: "leaf [flags] FILE", short: "a leaf", long: "Long leaf text.", args: "exact1", hooks: "PpRoO",
			flags: []cflag{str("out", "o"), boo("force", "f"), num("jobs", "j"), cnt("v", "v")}, version: "0.0.1"}
	}, [][]string{argv(), argv("a"), argv("a", "b"), argv("-o", "x", "a"), argv("a", "-o", "x"), argv("-fj3", "a"), argv("--force=false", "a"), argv("-vv", "a"),
		argv("--help"), argv("--version"), argv("a", "--nosuch"), argv("-"), argv("-", "a"), argv("--", "a"), argv("a", "--", "b"), argv("--out"), argv("-o")}},
	{"leafarbitrary", func() *cspec {
		return &cspec{use: "cat", short: "cat", runE: true, flags: []cflag{boo("n", "n")}}
	}, [][]string{argv(), argv("x"), argv("-n", "x", "y"), argv("--help"), argv("--bad")}},
	{"legacyroot", func() *cspec {
		return &cspec{use: "r", short: "root only has subs", subs: cmds(&cspec{use: "a", hooks: "R"}, &cspec{use: "b", hooks: "R", aliases: []string{"bee"}})}
	}, [][]string{argv(), argv("a"), argv("bee"), argv("c"), argv("c", "d"), argv("a", "extra"), argv("--help"), argv("help", "a")}},
}

func TestCobraDifferential(t *testing.T) {
	for _, sc := range cscenarios {
		for _, av := range sc.argv {
			name := sc.name + "/" + strings.Join(av, " ")
			want := urun(sc.tree(), av)
			got := orun(sc.tree(), av)
			if want != got {
				t.Errorf("%s: output differs\n--- upstream\n%s\n--- ours\n%s", name, want, got)
			}
			// A scenario that panics before running anything compares nothing:
			// it passed vacuously for a whole round of customisations once.
			if strings.HasPrefix(want.err, "PANIC") && !strings.Contains(sc.name, "panic") {
				t.Errorf("%s: vacuous, both packages panic: %s", name, want.err)
			}
		}
	}
}

// The global switches change command lookup; they are set for both packages
// at once and restored.
func TestCobraGlobalSwitches(t *testing.T) {
	type sw struct {
		name string
		set  func(v bool)
		argv [][]string
	}
	switches := []sw{
		{"prefix", func(v bool) { upstream.EnablePrefixMatching, ours.EnablePrefixMatching = v, v },
			[][]string{argv("se"), argv("s"), argv("ser", "80"), argv("get", "po"), argv("g", "n"), argv("ge", "nod"), argv("e"), argv("ex"), argv("sr"), argv("sr", "80"), argv("sv")}},
		{"nosort", func(v bool) { upstream.EnableCommandSorting, ours.EnableCommandSorting = !v, !v },
			[][]string{argv("--help"), argv("help"), argv("zzz")}},
		{"caseinsensitive", func(v bool) { upstream.EnableCaseInsensitive, ours.EnableCaseInsensitive = v, v },
			[][]string{argv("SERVE"), argv("Serve", "80"), argv("GET", "PODS"), argv("S"), argv("Get", "po")}},
		{"traversehooks", func(v bool) { upstream.EnableTraverseRunHooks, ours.EnableTraverseRunHooks = v, v },
			[][]string{argv("serve"), argv("get", "pods"), argv("get", "nodes"), argv("fail"), argv("failpre"), argv("failpersistent")}},
	}
	for _, s := range switches {
		for _, on := range []bool{true, false} {
			s.set(on)
			for _, av := range s.argv {
				want := urun(appTree(), av)
				got := orun(appTree(), av)
				if want != got {
					t.Errorf("%s=%v %v: output differs\n--- upstream\n%s\n--- ours\n%s", s.name, on, av, want, got)
				}
			}
			s.set(false)
		}
	}
}
