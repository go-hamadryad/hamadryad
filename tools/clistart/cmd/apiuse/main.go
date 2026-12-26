// apiuse counts, with go/types, which exported symbols of spf13/cobra and
// spf13/pflag a population of repositories really uses: per symbol the number
// of repositories and of use sites, and per package the uses of the symbols a
// compile-time substitute would rather keep out of its core.
//
// The population is a list in gorequires' format ("org/repo ..." per line).
// Each repository is shallow-cloned at its default branch under --corpus (an
// existing clone is read as it is, and its HEAD is printed), every go.mod in
// it that requires cobra or pflag is loaded with its tests, and every
// identifier resolving to an object of those packages is counted once per
// source position.
//
// What it does not see is printed with the answer: a repository that could not
// be cloned, a module that could not be loaded, files excluded by the host's
// build constraints. An unread repository is not an absence.
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/packages"
)

const (
	cobraPath = "github.com/spf13/cobra"
	pflagPath = "github.com/spf13/pflag"
	// hamadryadPath is the module that carries both libraries under its own
	// import paths; its symbols are reported as hamadryad/cobra.X, apart from
	// spf13's, because a change to them reaches different programs.
	hamadryadPath = "github.com/go-hamadryad/hamadryad"
)

var osExit = os.Exit

// load reads packages; the tests replace it to refuse a load.
var load = packages.Load

// cloneURL is where a repository is cloned from; the tests point it at a
// local repository.
var cloneURL = func(r repoRef) string { return "https://github.com/" + r.String() + ".git" }

// tracked reports whether an import path belongs to the two libraries.
func tracked(path string) bool {
	if rest, ok := strings.CutPrefix(path, hamadryadPath+"/"); ok {
		return rest == "cobra" || rest == "pflag" || strings.HasPrefix(rest, "cobra/") || strings.HasPrefix(rest, "pflag/")
	}
	return path == cobraPath || path == pflagPath || strings.HasPrefix(path, cobraPath+"/")
}

func short(path string) string {
	if rest, ok := strings.CutPrefix(path, hamadryadPath+"/"); ok {
		return "hamadryad/" + rest
	}
	return strings.TrimPrefix(path, "github.com/spf13/")
}

// use is one identifier resolving to a tracked object.
type use struct {
	Symbol string // cobra.Command.SetArgs, pflag.FlagSet.StringVarP, cobra.Command.Use
	Kind   string // func, method, field, type, var, const
	Access string // lit (composite-literal key), write (assigned), use
	Repo   string
	Module string // module directory relative to the repository
	Pkg    string
	Main   bool
	File   string
	Line   int
	Test   bool
}

// owners maps each exported struct field of a package to its type's name.
func owners(pkg *types.Package) map[*types.Var]string {
	m := map[*types.Var]string{}
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < st.NumFields(); i++ {
			m[st.Field(i)] = name
		}
	}
	return m
}

// symbolOf names an object the way the report prints it.
func symbolOf(obj types.Object, own map[*types.Var]string) (symbol, kind string) {
	p := short(obj.Pkg().Path())
	switch o := obj.(type) {
	case *types.Func:
		sig, _ := o.Type().(*types.Signature)
		if sig != nil && sig.Recv() != nil {
			t := sig.Recv().Type()
			if ptr, ok := t.(*types.Pointer); ok {
				t = ptr.Elem()
			}
			if n, ok := t.(*types.Named); ok {
				return p + "." + n.Obj().Name() + "." + o.Name(), "method"
			}
			return p + ".(interface)." + o.Name(), "method"
		}
		return p + "." + o.Name(), "func"
	case *types.Var:
		if o.IsField() {
			owner, ok := own[o.Origin()]
			if !ok {
				owner = "(struct)"
			}
			return p + "." + owner + "." + o.Name(), "field"
		}
		return p + "." + o.Name(), "var"
	case *types.TypeName:
		return p + "." + o.Name(), "type"
	case *types.Const:
		return p + "." + o.Name(), "const"
	}
	return p + "." + obj.Name(), "other"
}

// collect reports every identifier of files that resolves to an exported
// object of a tracked package.
func collect(fset *token.FileSet, files []*ast.File, info *types.Info, add func(u use, pos token.Position)) {
	own := map[*types.Package]map[*types.Var]string{}
	for _, f := range files {
		lit := map[*ast.Ident]bool{}
		written := map[*ast.Ident]bool{}
		mark := func(e ast.Expr) {
			for {
				p, ok := e.(*ast.ParenExpr)
				if !ok {
					break
				}
				e = p.X
			}
			if s, ok := e.(*ast.SelectorExpr); ok {
				written[s.Sel] = true
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if id, ok := kv.Key.(*ast.Ident); ok {
							lit[id] = true
						}
					}
				}
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					mark(l)
				}
			case *ast.IncDecStmt:
				mark(n.X)
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			// A node that is no identifier gives a nil key, which has no use.
			id, _ := n.(*ast.Ident)
			obj := info.Uses[id]
			_, isPkg := obj.(*types.PkgName)
			if obj == nil || isPkg || obj.Pkg() == nil || !obj.Exported() || !tracked(obj.Pkg().Path()) {
				return true
			}
			o, ok := own[obj.Pkg()]
			if !ok {
				o = owners(obj.Pkg())
				own[obj.Pkg()] = o
			}
			sym, kind := symbolOf(obj, o)
			access := "use"
			switch {
			case lit[id]:
				access = "lit"
			case written[id]:
				access = "write"
			}
			add(use{Symbol: sym, Kind: kind, Access: access}, fset.Position(id.Pos()))
			return true
		})
	}
}

// costly says why a use would sit outside a compile-time core, or "".
func costly(u use) string {
	sym := strings.TrimPrefix(u.Symbol, "hamadryad/")
	name := sym[strings.LastIndex(sym, ".")+1:]
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(name, s) {
				return true
			}
		}
		return false
	}
	switch {
	case strings.HasPrefix(sym, "cobra/doc."):
		return "doc generation"
	case strings.HasPrefix(sym, "cobra.") && has("Template"):
		return "text/template"
	case strings.HasPrefix(sym, "pflag.") && (has("IP") || name == "ParseIPv4Mask"):
		return "net"
	case sym == "cobra.OnInitialize" || sym == "cobra.OnFinalize":
		return "global initializers"
	case sym == "pflag.CommandLine" || (u.Kind == "func" && strings.HasPrefix(sym, "pflag.") &&
		name != "NewFlagSet" && name != "UnquoteUsage" && name != "PFlagFromGoFlag"):
		return "global CommandLine"
	case has("GoFlag"):
		return "stdlib flag bridge"
	case strings.HasPrefix(sym, "pflag.") && has("BytesHex", "BytesBase64", "StringTo"):
		return "encoding values"
	case sym == "cobra.Command.RemoveCommand" || sym == "cobra.Command.ResetCommands" ||
		sym == "cobra.Command.ResetFlags" || sym == "cobra.Command.SetHelpCommand" ||
		has("NormalizeFunc", "NormalizationFunc"):
		return "tree mutation"
	case sym == "cobra.Command.SetHelpFunc" || sym == "cobra.Command.SetUsageFunc" ||
		sym == "cobra.Command.SetFlagErrorFunc":
		return "render override"
	case strings.HasPrefix(sym, "cobra.") && (has("Completion", "ShellComp", "ValidArgsFunction", "MarkFlagFilename", "MarkFlagDirname", "MarkZshComp", "BashComp") ||
		strings.HasPrefix(name, "Gen")):
		return "completion"
	case u.Access == "write" && (u.Kind == "field" || u.Kind == "var"):
		return "exported write"
	}
	return ""
}

// repoRef is one line of a gorequires listing.
type repoRef struct{ Org, Name string }

func (r repoRef) String() string { return r.Org + "/" + r.Name }

// parseList reads "org/repo ..." lines; anything else is ignored.
func parseList(r io.Reader, into map[repoRef]bool) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || !strings.HasPrefix(f[1], "v") {
			continue
		}
		org, name, ok := strings.Cut(f[0], "/")
		if !ok || org == "" || name == "" || strings.Contains(name, "/") {
			continue
		}
		into[repoRef{org, name}] = true
	}
	return sc.Err()
}

// modules returns the directories under root whose go.mod requires a tracked
// module.
func modules(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != root && (n == "vendor" || n == "testdata" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "go.mod" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mf, err := modfile.ParseLax(path, data, nil)
		if err != nil {
			return nil
		}
		for _, r := range mf.Require {
			if tracked(r.Mod.Path) || r.Mod.Path == hamadryadPath {
				out = append(out, filepath.Dir(path))
				break
			}
		}
		return nil
	})
	return out, err
}

type modResult struct {
	Repo, Module string
	Uses         []use
	Packages     int
	Broken       int    // packages with errors
	Err          string // load failure: the module is unread
}

func loadModule(repo repoRef, repoDir, modDir string) modResult {
	rel, _ := filepath.Rel(repoDir, modDir)
	res := modResult{Repo: repo.String(), Module: rel}
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes |
			packages.NeedTypesInfo | packages.NeedImports,
		Dir:   modDir,
		Tests: true,
		Env:   append(os.Environ(), "GOWORK=off"),
	}
	pkgs, err := load(cfg, "./...")
	if err != nil {
		res.Err = err.Error()
		return res
	}
	seen := map[string]bool{}
	for _, p := range pkgs {
		res.Packages++
		if len(p.Errors) > 0 {
			res.Broken++
		}
		if p.TypesInfo == nil || p.Fset == nil {
			continue
		}
		pkgPath := strings.TrimSuffix(p.PkgPath, "_test")
		collect(p.Fset, p.Syntax, p.TypesInfo, func(u use, pos token.Position) {
			key := fmt.Sprintf("%s:%d", pos.Filename, pos.Offset)
			if seen[key] {
				return
			}
			seen[key] = true
			u.Repo, u.Module, u.Pkg, u.Main = res.Repo, rel, pkgPath, p.Name == "main"
			if f, err := filepath.Rel(repoDir, pos.Filename); err == nil {
				u.File = f
			} else {
				u.File = pos.Filename
			}
			u.Line = pos.Line
			u.Test = strings.HasSuffix(pos.Filename, "_test.go")
			res.Uses = append(res.Uses, u)
		})
	}
	return res
}

// api lists the exported surface of the tracked packages as seen from dir.
func api(dir string) (map[string]string, error) {
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedTypes, Dir: dir}
	pkgs, err := load(cfg, cobraPath, pflagPath, cobraPath+"/doc")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, p := range pkgs {
		if p.Types == nil {
			return nil, fmt.Errorf("%s: not loaded", p.PkgPath)
		}
		own := owners(p.Types)
		scope := p.Types.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			if !obj.Exported() {
				continue
			}
			sym, kind := symbolOf(obj, own)
			out[sym] = kind
			tn, ok := obj.(*types.TypeName)
			if !ok {
				continue
			}
			if st, ok := tn.Type().Underlying().(*types.Struct); ok {
				for i := 0; i < st.NumFields(); i++ {
					if f := st.Field(i); f.Exported() {
						out[short(p.PkgPath)+"."+name+"."+f.Name()] = "field"
					}
				}
			}
			ms := types.NewMethodSet(types.NewPointer(tn.Type()))
			if types.IsInterface(tn.Type()) {
				ms = types.NewMethodSet(tn.Type())
			}
			for i := 0; i < ms.Len(); i++ {
				if m := ms.At(i).Obj(); m.Exported() && m.Pkg() == p.Types {
					out[short(p.PkgPath)+"."+name+"."+m.Name()] = "method"
				}
			}
		}
	}
	return out, nil
}

type options struct {
	lists  []string
	corpus string
	apiDir string
	// inventory is fleetfind's inventory; it says how many repositories exist.
	inventory string
	jobs      int
	clone     func(repo repoRef, dest string) (head string, err error)
}

func gitClone(repo repoRef, dest string) (string, error) {
	if _, err := os.Stat(filepath.Join(dest, ".git")); err != nil {
		// git clone makes the leading directories itself.
		cmd := exec.Command("git", "clone", "--quiet", "--depth", "1", cloneURL(repo), dest)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
	}
	out, err := exec.Command("git", "-C", dest, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func run(w io.Writer, o options) error {
	set := map[repoRef]bool{}
	for _, l := range o.lists {
		f, err := os.Open(l)
		if err != nil {
			return err
		}
		err = parseList(f, set)
		f.Close()
		if err != nil {
			return err
		}
	}
	if len(set) == 0 {
		return fmt.Errorf("the lists name no repository: nothing was measured")
	}
	surface, err := api(o.apiDir)
	if err != nil {
		return fmt.Errorf("reading the libraries' own surface: %w", err)
	}
	repos := make([]repoRef, 0, len(set))
	for r := range set {
		repos = append(repos, r)
	}
	slices.SortFunc(repos, func(a, b repoRef) int { return cmp.Compare(a.String(), b.String()) })

	type repoResult struct {
		Head, Err string
		Mods      []modResult
	}
	results := make([]repoResult, len(repos))
	sem := make(chan struct{}, o.jobs)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// A repository that crashes the analysis is UNREAD, not the end of the census.
			defer func() {
				if p := recover(); p != nil {
					results[i].Err = fmt.Sprintf("analysis panicked: %v", p)
				}
			}()
			dest := filepath.Join(o.corpus, r.Org, r.Name)
			head, err := o.clone(r, dest)
			if err != nil {
				results[i].Err = err.Error()
				return
			}
			results[i].Head = head
			mods, err := modules(dest)
			if err != nil {
				results[i].Err = err.Error()
				return
			}
			for _, m := range mods {
				results[i].Mods = append(results[i].Mods, loadModule(r, dest, m))
			}
		}()
	}
	wg.Wait()

	var all []use
	var unreadRepos, unreadMods, brokenMods, noUse []string
	readRepos, readMods := 0, 0
	for i, r := range repos {
		rr := results[i]
		if rr.Err != "" {
			unreadRepos = append(unreadRepos, r.String()+": "+firstLine(rr.Err))
			continue
		}
		readRepos++
		n := 0
		for _, m := range rr.Mods {
			if m.Err != "" {
				unreadMods = append(unreadMods, m.Repo+" "+m.Module+": "+firstLine(m.Err))
				continue
			}
			readMods++
			if m.Broken > 0 {
				brokenMods = append(brokenMods, fmt.Sprintf("%s %s: %d of %d packages with errors", m.Repo, m.Module, m.Broken, m.Packages))
			}
			n += len(m.Uses)
			all = append(all, m.Uses...)
		}
		if n == 0 {
			noUse = append(noUse, r.String())
		}
	}

	fmt.Fprintf(w, "COVERAGE\n%d repositories listed, %d read, %d UNREAD; %d modules read, %d UNREAD, %d read with package errors (their counts are a floor); %d read repositories use neither library in source\n",
		len(repos), readRepos, len(unreadRepos), readMods, len(unreadMods), len(brokenMods), len(noUse))
	section(w, "UNREAD REPOSITORIES", unreadRepos)
	section(w, "UNREAD MODULES", unreadMods)
	section(w, "MODULES WITH PACKAGE ERRORS", brokenMods)
	section(w, "NO USE IN SOURCE", noUse)

	type agg struct {
		kind             string
		repos            map[string]bool
		sites, test, lit int
		write            int
		reason           string
	}
	by := map[string]*agg{}
	for _, u := range all {
		a := by[u.Symbol]
		if a == nil {
			a = &agg{kind: u.Kind, repos: map[string]bool{}}
			by[u.Symbol] = a
		}
		a.repos[u.Repo] = true
		a.sites++
		if u.Test {
			a.test++
		}
		switch u.Access {
		case "lit":
			a.lit++
		case "write":
			a.write++
		}
		if r := costly(u); r != "" && (a.reason == "" || r != "exported write") {
			a.reason = r
		}
	}
	names := make([]string, 0, len(by))
	for s := range by {
		names = append(names, s)
	}
	// Most repositories first, then most sites, then by name.
	slices.SortFunc(names, func(x, y string) int {
		a, b := by[x], by[y]
		return cmp.Or(cmp.Compare(len(b.repos), len(a.repos)), cmp.Compare(b.sites, a.sites), cmp.Compare(x, y))
	})
	core, extra := 0, 0
	fmt.Fprintf(w, "\nSYMBOLS (class, repositories, sites, of which in tests, literal keys, writes, kind, symbol, reason)\n")
	for _, s := range names {
		a := by[s]
		class := "core "
		if a.reason != "" {
			class = "extra"
			extra++
		} else {
			core++
		}
		fmt.Fprintf(w, "%s %4d %6d %6d %6d %5d  %-6s %s  %s\n", class, len(a.repos), a.sites, a.test, a.lit, a.write, a.kind, s, a.reason)
	}

	var unused []string
	for s := range surface {
		if by[s] == nil {
			unused = append(unused, s)
		}
	}
	sort.Strings(unused)
	fmt.Fprintf(w, "\nTOTALS\n%d exported symbols in the libraries' surface (cobra, pflag, cobra/doc as required by %s); %d used: %d core, %d costly-extra; %d unused; %d sites\n",
		len(surface), o.apiDir, len(by), core, extra, len(unused), len(all))

	fmt.Fprintf(w, "\nCOSTLY USES BY PACKAGE (reason, symbol, access, file:line)\n")
	slices.SortStableFunc(all, func(a, b use) int {
		return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Pkg, b.Pkg), cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
	})
	last := ""
	tally := map[string]*reasonTally{}
	pk := map[string]bool{}
	rp := map[string]bool{}
	for _, u := range all {
		r := costly(u)
		if r == "" {
			continue
		}
		head := u.Repo + " " + u.Pkg
		if u.Main {
			head += " [main]"
		}
		if head != last {
			fmt.Fprintf(w, "%s\n", head)
			last = head
		}
		pk[head] = true
		rp[u.Repo] = true
		t := tally[r]
		if t == nil {
			t = &reasonTally{repos: map[string]bool{}, pkgs: map[string]bool{}}
			tally[r] = t
		}
		t.repos[u.Repo], t.pkgs[head] = true, true
		t.sites++
		if u.Test {
			t.test++
		}
		fmt.Fprintf(w, "    %-20s %-45s %-5s %s:%d\n", r, u.Symbol, u.Access, u.File, u.Line)
	}
	fmt.Fprintf(w, "%d packages in %d repositories hold a costly use\n", len(pk), len(rp))

	fmt.Fprintf(w, "\nREASONS (repositories, packages, sites, of which in tests, reason: repositories)\n")
	reasons := make([]string, 0, len(tally))
	for r := range tally {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	for _, r := range reasons {
		t := tally[r]
		in := make([]string, 0, len(t.repos))
		for n := range t.repos {
			in = append(in, n)
		}
		sort.Strings(in)
		fmt.Fprintf(w, "%4d %4d %5d %5d  %s: %s\n", len(t.repos), len(t.pkgs), t.sites, t.test, r, strings.Join(in, " "))
	}

	if err := orgCoverage(w, o.inventory, repos, func(i int) bool { return results[i].Err == "" }); err != nil {
		return err
	}

	section(w, "UNUSED", unused)
	if len(unreadRepos)+len(unreadMods) > 0 {
		return errUnread
	}
	return nil
}

type reasonTally struct {
	repos, pkgs map[string]bool
	sites, test int
}

// orgCoverage prints, per organisation, how many repositories the inventory
// holds, how many of them the lists name and how many of those were read.
// Without an inventory the first column cannot be known and is printed as "?".
func orgCoverage(w io.Writer, inventory string, repos []repoRef, read func(i int) bool) error {
	exist := map[string]int{}
	total := 0
	if inventory != "" {
		data, err := os.ReadFile(inventory)
		if err != nil {
			return err
		}
		var inv struct {
			Repos []struct {
				Org      string `json:"org"`
				Archived bool   `json:"archived"`
			} `json:"repos"`
		}
		if err := json.Unmarshal(data, &inv); err != nil {
			return fmt.Errorf("%s: %w", inventory, err)
		}
		if len(inv.Repos) == 0 {
			return fmt.Errorf("%s: no repository in the inventory, so it says nothing about what exists", inventory)
		}
		for _, r := range inv.Repos {
			if !r.Archived {
				exist[r.Org]++
				total++
			}
		}
	}
	listed, got := map[string]int{}, map[string]int{}
	for i, r := range repos {
		listed[r.Org]++
		if read(i) {
			got[r.Org]++
		}
	}
	orgs := make([]string, 0, len(listed))
	for o := range listed {
		orgs = append(orgs, o)
	}
	sort.Strings(orgs)
	fmt.Fprintf(w, "\nPER ORGANISATION (repositories existing unarchived in the inventory, requiring cobra or pflag, read)\n")
	for _, o := range orgs {
		e := "?"
		if inventory != "" {
			e = fmt.Sprint(exist[o])
		}
		fmt.Fprintf(w, "%5s %4d %4d  %s\n", e, listed[o], got[o], o)
	}
	if inventory != "" {
		fmt.Fprintf(w, "%d organisations in the inventory (%d unarchived repositories); %d of them hold a listed repository\n", len(exist), total, len(orgs))
	}
	return nil
}

var errUnread = fmt.Errorf("some repository or module is UNREAD: every count is a floor")

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func section(w io.Writer, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s (%d)\n", title, len(lines))
	for _, l := range lines {
		fmt.Fprintf(w, "    %s\n", l)
	}
}

// RootCmd builds the command.
func RootCmd() *cobra.Command {
	o := options{clone: gitClone}
	cmd := &cobra.Command{
		Use:   "apiuse --list FILE --corpus DIR",
		Short: "count the cobra and pflag symbols a population of repositories uses",
		Long: "Counts, with go/types, the exported cobra and pflag symbols used by the\n" +
			"repositories a gorequires listing names: repositories and sites per symbol,\n" +
			"and per package the uses a compile-time core would leave to an extra.\n\n" +
			"Exit status: 0 everything listed was read, 1 something is UNREAD (the counts\n" +
			"are then a floor), 2 the census could not be taken.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.OutOrStdout(), o)
		},
	}
	cmd.Flags().StringArrayVar(&o.lists, "list", nil, "a gorequires listing (repeatable)")
	cmd.Flags().StringVar(&o.corpus, "corpus", "", "durable directory holding the clones, as DIR/<org>/<repo>")
	cmd.Flags().StringVar(&o.apiDir, "api-dir", ".", "a module requiring cobra and pflag, from which their own surface is read")
	cmd.Flags().StringVar(&o.inventory, "inventory", "", "fleetfind's inventory, for the number of repositories existing per organisation")
	cmd.Flags().IntVar(&o.jobs, "jobs", 4, "repositories read at once")
	_ = cmd.MarkFlagRequired("list")
	_ = cmd.MarkFlagRequired("corpus")
	return cmd
}

func main() {
	err := RootCmd().Execute()
	switch {
	case err == nil:
	case err == errUnread:
		fmt.Fprintln(os.Stderr, "apiuse:", err)
		osExit(1)
	default:
		fmt.Fprintln(os.Stderr, "apiuse:", err)
		osExit(2)
	}
}
