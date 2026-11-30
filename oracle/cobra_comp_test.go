package oracle

// The completion engine and the shell generators. Completion functions,
// directives, file and directory completions, ActiveHelp, the environment
// switches and every generator are driven on both packages and compared.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

// compBehaviour is the completion function shared by both packages: what it
// answers depends on the prefix typed, so one function reaches every
// directive.
func compBehaviour(args []string, toComplete string) (comps []string, dir int, help []string) {
	switch {
	case strings.HasPrefix(toComplete, "err"):
		return []string{"ignored"}, int(upstream.ShellCompDirectiveError), nil
	case strings.HasPrefix(toComplete, "ns"):
		return []string{"ns1", "ns2\tsecond"}, int(upstream.ShellCompDirectiveNoSpace), nil
	case strings.HasPrefix(toComplete, "ext"):
		return []string{"go", "txt"}, int(upstream.ShellCompDirectiveFilterFileExt), nil
	case strings.HasPrefix(toComplete, "dirs"):
		return []string{"sub/dir"}, int(upstream.ShellCompDirectiveFilterDirs), nil
	case strings.HasPrefix(toComplete, "keep"):
		return []string{"b", "a"}, int(upstream.ShellCompDirectiveKeepOrder), nil
	case strings.HasPrefix(toComplete, "all"):
		return []string{"x\ty"}, int(upstream.ShellCompDirectiveNoSpace | upstream.ShellCompDirectiveNoFileComp | upstream.ShellCompDirectiveKeepOrder), nil
	case strings.HasPrefix(toComplete, "big"):
		return nil, 1 << 9, nil
	case strings.HasPrefix(toComplete, "help"):
		return []string{"h1\tfirst"}, int(upstream.ShellCompDirectiveNoFileComp), []string{"first help", "second help"}
	case strings.HasPrefix(toComplete, "lonely"):
		return nil, int(upstream.ShellCompDirectiveNoFileComp), []string{"only help"}
	case strings.HasPrefix(toComplete, "args"):
		return []string{strings.Join(args, "+")}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "dflt"):
		return nil, int(upstream.ShellCompDirectiveDefault), nil
	case strings.HasPrefix(toComplete, "nl"):
		return []string{"multi\tdesc\nline2", "a\nb"}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "one"):
		return []string{"one"}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "eqone"):
		return []string{"key="}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "eqtwo"):
		return []string{"key=", "other="}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "eqmix"):
		return []string{"plain"}, int(upstream.ShellCompDirectiveNoFileComp), nil
	case strings.HasPrefix(toComplete, "sp"):
		return []string{"a b", "c\"d", "e\\f", "g$h"}, int(upstream.ShellCompDirectiveNoFileComp), nil
	}
	return []string{"one\tfirst", "two", "three\tthird", "ones"}, int(upstream.ShellCompDirectiveNoFileComp), nil
}

func uapplyComp(c *upstream.Command, comp []string) {
	fn := func(_ *upstream.Command, args []string, toComplete string) ([]string, upstream.ShellCompDirective) {
		comps, dir, help := compBehaviour(args, toComplete)
		for _, h := range help {
			comps = upstream.AppendActiveHelp(comps, h)
		}
		return comps, upstream.ShellCompDirective(dir)
	}
	for _, name := range comp {
		switch name {
		case "vafunc":
			c.ValidArgsFunction = fn
		case "flagcomp":
			for _, f := range []string{"color", "level", "port"} {
				if c.Flag(f) != nil {
					_ = c.RegisterFlagCompletionFunc(f, fn)
				}
			}
		case "flagdup":
			_ = c.RegisterFlagCompletionFunc("color", fn)
			if err := c.RegisterFlagCompletionFunc("color", fn); err == nil {
				panic("duplicate registration accepted")
			}
			if err := c.RegisterFlagCompletionFunc("nosuch", fn); err == nil {
				panic("unknown flag accepted")
			}
		case "filenames":
			_ = c.MarkFlagFilename("cfg", "yaml", "yml")
			_ = c.MarkFlagFilename("any")
			_ = c.MarkFlagDirname("dir")
			_ = c.MarkPersistentFlagFilename("pcfg", "json")
			_ = c.MarkPersistentFlagDirname("pdir")
			_ = c.MarkFlagCustom("cust", "__custom_func")
			_ = c.Flags().SetAnnotation("sdir", upstream.BashCompSubdirsInDir, []string{"subd"})
			_ = c.Flags().SetAnnotation("sdir2", upstream.BashCompSubdirsInDir, []string{"a", "b"})
		case "bashfunc":
			c.BashCompletionFunction = "__app_custom() {\n    :\n}\n"
		case "defdirective":
			d := upstream.ShellCompDirectiveNoFileComp | upstream.ShellCompDirectiveNoSpace
			c.CompletionOptions.DefaultShellCompDirective = &d
		case "defdirective2":
			d := upstream.ShellCompDirectiveNoSpace
			c.CompletionOptions.DefaultShellCompDirective = &d
		case "nointerspersed":
			c.Flags().SetInterspersed(false)
		case "argaliases":
			c.ArgAliases = []string{"zeta", "zed", "alpha2"}
		case "hiddencomp":
			c.CompletionOptions.HiddenDefaultCmd = true
		case "nodescflag":
			c.CompletionOptions.DisableNoDescFlag = true
		case "nodescs":
			c.CompletionOptions.DisableDescriptions = true
		}
	}
}

func oapplyComp(c *ours.Command, comp []string) {
	fn := func(_ *ours.Command, args []string, toComplete string) ([]string, ours.ShellCompDirective) {
		comps, dir, help := compBehaviour(args, toComplete)
		for _, h := range help {
			comps = ours.AppendActiveHelp(comps, h)
		}
		return comps, ours.ShellCompDirective(dir)
	}
	for _, name := range comp {
		switch name {
		case "vafunc":
			c.ValidArgsFunction = fn
		case "flagcomp":
			for _, f := range []string{"color", "level", "port"} {
				if c.Flag(f) != nil {
					_ = c.RegisterFlagCompletionFunc(f, fn)
				}
			}
		case "flagdup":
			_ = c.RegisterFlagCompletionFunc("color", fn)
			if err := c.RegisterFlagCompletionFunc("color", fn); err == nil {
				panic("duplicate registration accepted")
			}
			if err := c.RegisterFlagCompletionFunc("nosuch", fn); err == nil {
				panic("unknown flag accepted")
			}
		case "filenames":
			_ = c.MarkFlagFilename("cfg", "yaml", "yml")
			_ = c.MarkFlagFilename("any")
			_ = c.MarkFlagDirname("dir")
			_ = c.MarkPersistentFlagFilename("pcfg", "json")
			_ = c.MarkPersistentFlagDirname("pdir")
			_ = c.MarkFlagCustom("cust", "__custom_func")
			_ = c.Flags().SetAnnotation("sdir", ours.BashCompSubdirsInDir, []string{"subd"})
			_ = c.Flags().SetAnnotation("sdir2", ours.BashCompSubdirsInDir, []string{"a", "b"})
		case "bashfunc":
			c.BashCompletionFunction = "__app_custom() {\n    :\n}\n"
		case "defdirective":
			d := ours.ShellCompDirectiveNoFileComp | ours.ShellCompDirectiveNoSpace
			c.CompletionOptions.DefaultShellCompDirective = &d
		case "defdirective2":
			d := ours.ShellCompDirectiveNoSpace
			c.CompletionOptions.DefaultShellCompDirective = &d
		case "nointerspersed":
			c.Flags().SetInterspersed(false)
		case "argaliases":
			c.ArgAliases = []string{"zeta", "zed", "alpha2"}
		case "hiddencomp":
			c.CompletionOptions.HiddenDefaultCmd = true
		case "nodescflag":
			c.CompletionOptions.DisableNoDescFlag = true
		case "nodescs":
			c.CompletionOptions.DisableDescriptions = true
		}
	}
}

func compTree(root ...string) func() *cspec {
	return func() *cspec {
		return &cspec{
			use: "app", short: "completion app", hooks: "R", comp: append([]string{"flagcomp", "filenames", "bashfunc"}, root...),
			pflags: []cflag{str("pcfg", ""), str("pdir", ""), str("level", "l"), boo("verbose", "v"),
				{kind: "string", name: "hid", hidden: true}, {kind: "string", name: "dep", deprecated: "old"}},
			flags: []cflag{str("cfg", "c"), str("any", ""), str("dir", ""), str("color", ""), str("cust", ""), str("sdir", ""), str("sdir2", ""),
				{kind: "string", name: "opt", short: "o", noOpt: "dflt"}, req(str("must", "m")), num("port", "p")},
			subs: cmds(
				&cspec{use: "va", short: "valid args func", hooks: "R", args: "arbitrary", comp: []string{"vafunc"}, aliases: []string{"vee"},
					flags: []cflag{str("sflag", "s"), boo("bflag", "b")}},
				&cspec{use: "vl", short: "static valid args", hooks: "R", args: "valid", validArgs: []string{"alpha", "beta\tthe second", "alps"}, aliases: []string{"vlist"}},
				&cspec{use: "raw", short: "no flag parsing", hooks: "R", noFlagParse: true, comp: []string{"vafunc"}},
				&cspec{use: "hid", short: "hidden", hooks: "R", hidden: true},
				&cspec{use: "dep", short: "deprecated", hooks: "R", deprecated: "gone"},
				&cspec{use: "nest", short: "nested", subs: cmds(
					&cspec{use: "deep", short: "deeper", hooks: "R", comp: []string{"vafunc"}, flags: []cflag{str("dflag", "d")}},
					&cspec{use: "deeper", short: "deepest", hooks: "R"},
				)},
				&cspec{use: "mx", short: "mutex", hooks: "R", flags: []cflag{str("a", ""), str("b", ""), str("c", "")},
					mutex: [][]string{{"a", "b"}}, together: [][]string{{"b", "c"}}},
			),
		}
	}
}

func compArgv() [][]string {
	prefixes := [][]string{
		{}, {"va"}, {"vee"}, {"vl"}, {"raw"}, {"nest"}, {"nest", "deep"}, {"mx"}, {"nosuch"}, {"help"}, {"help", "nest"}, {"va", "x"}, {"va", "--sflag", "q"},
	}
	tails := []string{
		"", "o", "one", "err", "ns", "ext", "dirs", "keep", "all", "big", "help", "lonely", "args", "dflt", "nl", "sp", "-", "--", "--c", "--cfg=",
		"--cfg", "--color", "--color=", "--color=r", "--level", "--level=", "-l", "-l=", "-c", "-c=y", "-cy", "-vl", "-vc", "-o", "--opt", "--opt=", "--opt=x",
		"--any=", "--dir=", "--hid", "--dep", "--port=", "--port", "--help", "--version", "--verbose=", "--verbose", "--no", "--=", "---", "-x", "--must=", "--nosuch=", "--nosuch",
		"v", "t", "a", "al", "b", "d", "de", "dee", "n", "ne", "h", "m",
	}
	var av [][]string
	for _, p := range prefixes {
		for _, tl := range tails {
			av = append(av, append(append([]string{"__complete"}, p...), tl))
		}
		// flag values given as separate words, a terminator, and previous args
		for _, mid := range [][]string{{"--color"}, {"-c"}, {"--level", "3"}, {"--opt"}, {"--verbose"}, {"--"}, {"x", "y"}, {"--nosuch"}, {"--cfg=a"}, {"-vl"}} {
			for _, tl := range []string{"", "r", "one", "args"} {
				av = append(av, append(append(append([]string{"__complete"}, p...), mid...), tl))
			}
		}
	}
	for _, p := range prefixes[:4] {
		av = append(av, append(append([]string{"__completeNoDesc"}, p...), ""), append(append([]string{"__completeNoDesc"}, p...), "o"))
	}
	av = append(av, argv("__complete"), argv("__completeNoDesc"), argv("completion", "bash"), argv("completion", "zsh", "--no-descriptions"),
		argv("completion", "fish"), argv("completion", "fish", "--no-descriptions"), argv("completion", "powershell"), argv("completion", "powershell", "--no-descriptions"),
		argv("completion", "bash", "--no-descriptions"), argv("completion", "bash", "extra"), argv("completion", "--help"), argv("completion", "zsh", "--help"),
		argv("--help"), argv("help", "completion"), argv("__complete", "completion", ""), argv("__complete", "completion", "bash", ""), argv("__complete", "completion", "bash", "--"),
		argv("__complete", "completion", "-"))
	return av
}

func init() {
	cscenarios = append(cscenarios,
		scn{"comp-tree", compTree(), compArgv()},
		scn{"comp-defdirective", compTree("defdirective"), [][]string{
			argv("__complete", ""), argv("__complete", "nosuch", ""), argv("__complete", "va", ""), argv("__complete", "nest", ""), argv("__complete", "--cfg", ""), argv("__complete", "--color", "")}},
		scn{"comp-hidden", compTree("hiddencomp"), [][]string{
			argv("__complete", ""), argv("--help"), argv("completion", "bash"), argv("__complete", "completion", ""), argv("help", "completion")}},
		scn{"comp-nodescflag", compTree("nodescflag"), [][]string{
			argv("completion", "bash", "--help"), argv("completion", "zsh", "--no-descriptions"), argv("completion", "zsh"), argv("__complete", "va", "")}},
		scn{"comp-nodescs", compTree("nodescs"), [][]string{
			argv("completion", "bash", "--help"), argv("completion", "bash"), argv("completion", "fish"), argv("__complete", "va", ""), argv("__complete", ""),
			argv("completion", "zsh"), argv("completion", "powershell")}},
		scn{"comp-traverse", func() *cspec { t := compTree()(); t.traverse = true; return t }, [][]string{
			argv("__complete", "--level", "3", "va", ""), argv("__complete", "-v", "nest", "deep", ""), argv("__complete", "--cfg", "x", "va", "o"),
			argv("__complete", "--level", ""), argv("__complete", "--nosuch", "va", ""), argv("__complete", "-v", "")}},
		scn{"comp-flagdup", compTree("flagdup"), [][]string{argv("__complete", "--color", "")}},
		scn{"comp-leafroot", func() *cspec {
			return &cspec{use: "solo", short: "one command", hooks: "R", comp: []string{"vafunc"}, flags: []cflag{str("f", "f")}, args: "arbitrary"}
		}, [][]string{argv("__complete", ""), argv("__complete", "o"), argv("__complete", "--f", ""), argv("__complete", "-f", ""), argv("__complete", "-"), argv("completion", "bash"), argv("completion")}},
		scn{"comp-onesub", func() *cspec {
			return &cspec{use: "one", short: "one sub", subs: cmds(&cspec{use: "x", short: "x", hooks: "R"})}
		}, [][]string{argv("__complete", ""), argv("__complete", "x", ""), argv("completion", "bash"), argv("--help")}},
		scn{"comp-dashname", func() *cspec {
			return &cspec{use: "my-app:x [flags]", short: "dash name", hooks: "R", comp: []string{"vafunc", "bashfunc"},
				flags: []cflag{str("a-b", ""), str("c_d", "")}, subs: cmds(&cspec{use: "sub-cmd", short: "s", hooks: "R", aliases: []string{"sc"}, comp: []string{"vafunc"}}, &cspec{use: "o_ther", short: "o", hooks: "R"})}
		}, [][]string{argv("__complete", ""), argv("__complete", "sub-cmd", ""), argv("__complete", "sc", "o"), argv("completion", "bash"), argv("completion", "zsh"),
			argv("completion", "fish"), argv("completion", "powershell"), argv("completion", "bash", "--no-descriptions")}},
	)
}

type gen struct {
	name string
	u    func(*upstream.Command, *strings.Builder) error
	o    func(*ours.Command, *strings.Builder) error
}

var generators = []gen{
	{"bash", func(c *upstream.Command, w *strings.Builder) error { return c.GenBashCompletion(w) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenBashCompletion(w) }},
	{"bashv2", func(c *upstream.Command, w *strings.Builder) error { return c.GenBashCompletionV2(w, true) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenBashCompletionV2(w, true) }},
	{"bashv2nodesc", func(c *upstream.Command, w *strings.Builder) error { return c.GenBashCompletionV2(w, false) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenBashCompletionV2(w, false) }},
	{"zsh", func(c *upstream.Command, w *strings.Builder) error { return c.GenZshCompletion(w) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenZshCompletion(w) }},
	{"zshnodesc", func(c *upstream.Command, w *strings.Builder) error { return c.GenZshCompletionNoDesc(w) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenZshCompletionNoDesc(w) }},
	{"fish", func(c *upstream.Command, w *strings.Builder) error { return c.GenFishCompletion(w, true) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenFishCompletion(w, true) }},
	{"fishnodesc", func(c *upstream.Command, w *strings.Builder) error { return c.GenFishCompletion(w, false) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenFishCompletion(w, false) }},
	{"powershell", func(c *upstream.Command, w *strings.Builder) error { return c.GenPowerShellCompletionWithDesc(w) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenPowerShellCompletionWithDesc(w) }},
	{"powershellnodesc", func(c *upstream.Command, w *strings.Builder) error { return c.GenPowerShellCompletion(w) },
		func(c *ours.Command, w *strings.Builder) error { return c.GenPowerShellCompletion(w) }},
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestCobraGenerators(t *testing.T) {
	trees := []struct {
		name string
		tree func() *cspec
	}{
		{"comp", compTree()}, {"hreq", func() *cspec { return scenarioTree(t, "comp-hiddenrequired") }}, {"app", appTree}, {"dash", func() *cspec { return scenarioTree(t, "comp-dashname") }},
		{"empty", func() *cspec { return &cspec{use: "x"} }},
	}
	for _, tr := range trees {
		for _, g := range generators {
			var l strings.Builder
			var ub, ob strings.Builder
			uerr := g.u(ubuild(tr.tree(), &l), &ub)
			oerr := g.o(obuild(tr.tree(), &l), &ob)
			if ub.String() != ob.String() || ub.Len() == 0 || (uerr == nil) != (oerr == nil) {
				t.Errorf("%s/%s: output differs (upstream %d bytes err %v, ours %d bytes err %v)", tr.name, g.name, ub.Len(), uerr, ob.Len(), oerr)
			}
		}
	}
}

func scenarioTree(t *testing.T, name string) *cspec {
	for _, sc := range cscenarios {
		if sc.name == name {
			return sc.tree()
		}
	}
	t.Fatalf("no scenario %q", name)
	return nil
}

// A writer that fails turns every generator's last step into an error.
func TestCobraGeneratorsWriteError(t *testing.T) {
	for _, g := range generators {
		var l strings.Builder
		var u, o error
		func() {
			defer func() { _ = recover() }()
			u = genWith(t, g.name, ubuild(compTree()(), &l))
		}()
		func() {
			defer func() { _ = recover() }()
			o = genWithOurs(t, g.name, obuild(compTree()(), &l))
		}()
		if u == nil || o == nil || u.Error() != o.Error() {
			t.Errorf("%s with a failing writer: upstream %v, ours %v", g.name, u, o)
		}
	}
}

func genWith(t *testing.T, name string, c *upstream.Command) error {
	w := failWriter{}
	switch name {
	case "bash":
		return c.GenBashCompletion(w)
	case "bashv2":
		return c.GenBashCompletionV2(w, true)
	case "bashv2nodesc":
		return c.GenBashCompletionV2(w, false)
	case "zsh":
		return c.GenZshCompletion(w)
	case "zshnodesc":
		return c.GenZshCompletionNoDesc(w)
	case "fish":
		return c.GenFishCompletion(w, true)
	case "fishnodesc":
		return c.GenFishCompletion(w, false)
	case "powershell":
		return c.GenPowerShellCompletionWithDesc(w)
	case "powershellnodesc":
		return c.GenPowerShellCompletion(w)
	}
	t.Fatalf("no generator %q", name)
	return nil
}

func genWithOurs(t *testing.T, name string, c *ours.Command) error {
	w := failWriter{}
	switch name {
	case "bash":
		return c.GenBashCompletion(w)
	case "bashv2":
		return c.GenBashCompletionV2(w, true)
	case "bashv2nodesc":
		return c.GenBashCompletionV2(w, false)
	case "zsh":
		return c.GenZshCompletion(w)
	case "zshnodesc":
		return c.GenZshCompletionNoDesc(w)
	case "fish":
		return c.GenFishCompletion(w, true)
	case "fishnodesc":
		return c.GenFishCompletion(w, false)
	case "powershell":
		return c.GenPowerShellCompletionWithDesc(w)
	case "powershellnodesc":
		return c.GenPowerShellCompletion(w)
	}
	t.Fatalf("no generator %q", name)
	return nil
}

// The environment switches of the completion engine, and its debug file.
func TestCobraCompletionEnvironment(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"none", nil},
		{"activehelp-off", map[string]string{"COBRA_ACTIVE_HELP": "0"}},
		{"activehelp-app-off", map[string]string{"APP_ACTIVE_HELP": "0"}},
		{"activehelp-config", map[string]string{"APP_ACTIVE_HELP": "verbose"}},
		{"activehelp-empty", map[string]string{"COBRA_ACTIVE_HELP": ""}},
		{"descriptions-off", map[string]string{"COBRA_COMPLETION_DESCRIPTIONS": "false"}},
		{"descriptions-zero", map[string]string{"COBRA_COMPLETION_DESCRIPTIONS": "0"}},
		{"descriptions-on", map[string]string{"COBRA_COMPLETION_DESCRIPTIONS": "true"}},
		{"descriptions-junk", map[string]string{"COBRA_COMPLETION_DESCRIPTIONS": "maybe"}},
	}
	argvs := [][]string{
		argv("__complete", "va", ""), argv("__complete", "va", "help"), argv("__complete", "va", "lonely"), argv("__complete", ""),
		argv("__complete", "vl", ""), argv("__complete", "nosuch", ""),
	}
	for _, cs := range cases {
		for k, v := range cs.env {
			t.Setenv(k, v)
		}
		for _, av := range argvs {
			want := urun(compTree()(), av)
			got := orun(compTree()(), av)
			if want != got {
				t.Errorf("%s %v: output differs\n--- upstream\n%s\n--- ours\n%s", cs.name, av, want, got)
			}
		}
		for k := range cs.env {
			t.Setenv(k, "")
			_ = os.Unsetenv(k)
		}
	}
}

func TestCobraCompletionDebugFile(t *testing.T) {
	dir := t.TempDir()
	run := func(path string, f func()) string {
		t.Setenv("BASH_COMP_DEBUG_FILE", path)
		f()
		b, _ := os.ReadFile(path)
		return strings.ReplaceAll(string(b), path, "FILE")
	}
	logged := 0
	defer func() {
		if logged == 0 {
			t.Error("no run wrote to the debug file: the comparison is vacuous")
		}
	}()
	for _, av := range [][]string{
		argv("__complete", "va", ""), argv("__complete", "va", "err"), argv("__complete", "--cfg", "x", "nest", "deep", "o"),
		argv("__complete", "nosuch", ""), argv("__complete", "--color", "r"), argv("__complete", "va", "--sflag=")} {
		up := filepath.Join(dir, "u.log")
		op := filepath.Join(dir, "o.log")
		_ = os.Remove(up)
		_ = os.Remove(op)
		var uo, oo coutcome
		ud := run(up, func() { uo = urun(compTree()(), av) })
		od := run(op, func() { oo = orun(compTree()(), av) })
		logged += len(ud)
		if uo != oo || strings.ReplaceAll(ud, "u.log", "x.log") != strings.ReplaceAll(od, "o.log", "x.log") {
			t.Errorf("%v: debug output differs\n--- upstream\n%s\n%s\n--- ours\n%s\n%s", av, uo, ud, oo, od)
		}
	}
	t.Setenv("BASH_COMP_DEBUG_FILE", "")
}

// CompDebug and CompError write to the debug file and, on request, to the
// error stream.
func TestCobraCompDebugHelpers(t *testing.T) {
	dir := t.TempDir()
	for _, toErr := range []bool{true, false} {
		for _, path := range []string{"", filepath.Join(dir, "d.log"), filepath.Join(dir, "no", "such", "dir.log")} {
			t.Setenv("BASH_COMP_DEBUG_FILE", path)
			_ = os.Remove(path)
			uerr := captureStderr(t, func() {
				upstream.CompDebug("msg one", toErr)
				upstream.CompDebugln("msg two", toErr)
				upstream.CompError("msg three")
				upstream.CompErrorln("msg four")
			})
			var u []byte
			if path != "" {
				u, _ = os.ReadFile(path)
				_ = os.Remove(path)
			}
			oerr := captureStderr(t, func() {
				ours.CompDebug("msg one", toErr)
				ours.CompDebugln("msg two", toErr)
				ours.CompError("msg three")
				ours.CompErrorln("msg four")
			})
			if uerr != oerr {
				t.Errorf("toErr=%v path=%q: stderr upstream %q, ours %q", toErr, path, uerr, oerr)
			}
			if toErr && !strings.Contains(uerr, "msg one") {
				t.Errorf("toErr=%v: CompDebug wrote nothing to the error stream: %q", toErr, uerr)
			}
			var o []byte
			if path != "" {
				o, _ = os.ReadFile(path)
			}
			if string(u) != string(o) {
				t.Errorf("toErr=%v path=%q: upstream %q, ours %q", toErr, path, u, o)
			}
		}
	}
	t.Setenv("BASH_COMP_DEBUG_FILE", "")
}
