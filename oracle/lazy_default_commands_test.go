package oracle

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	ucobra "github.com/spf13/cobra"
)

// ldTree is one command tree seen through the same closures for upstream and
// for hamadryad, so a single sequence driver compares them.
type ldTree struct {
	add     func(name string)
	remove0 func()
	reset   func()
	copyAdd func() string // by-value copy, then add on both; returns both lists
	names   func() string // Commands(), in the order it gives
	find    func(args []string) string
	pads    func() string
	exec    func(args []string) string
	sorting func(on bool)
}

func ldUp(n int, disable bool, ver bool) *ldTree {
	p := &ucobra.Command{Use: "p", Run: func(*ucobra.Command, []string) {}}
	if ver {
		p.Version = "1.0"
	}
	p.CompletionOptions.DisableDefaultCmd = disable
	for i := 0; i < n; i++ {
		p.AddCommand(&ucobra.Command{Use: string(rune('a' + i)), Run: func(*ucobra.Command, []string) {}})
	}
	return &ldTree{
		add: func(s string) { p.AddCommand(&ucobra.Command{Use: s, Run: func(*ucobra.Command, []string) {}}) },
		remove0: func() {
			if cs := p.Commands(); len(cs) > 0 {
				p.RemoveCommand(cs[0])
			}
		},
		reset: p.ResetCommands,
		copyAdd: func() string {
			cp := *p
			p.AddCommand(&ucobra.Command{Use: "mine"})
			cp.AddCommand(&ucobra.Command{Use: "theirs"})
			return names(p.Commands()) + "/" + names(cp.Commands())
		},
		names: func() string { return names(p.Commands()) },
		find: func(a []string) string {
			c, rest, err := p.Find(a)
			return fmt.Sprint(c.Name(), rest, err)
		},
		pads: func() string {
			return fmt.Sprint(p.CommandPathPadding(), p.UsagePadding(), p.NamePadding())
		},
		exec: func(a []string) string {
			var b bytes.Buffer
			p.SetOut(&b)
			p.SetErr(&b)
			p.SetArgs(a)
			err := p.Execute()
			return b.String() + fmt.Sprint(err)
		},
		sorting: func(on bool) { ucobra.EnableCommandSorting = on },
	}
}

func ldHam(n int, disable bool, ver bool) *ldTree {
	p := &hcobra.Command{Use: "p", Run: func(*hcobra.Command, []string) {}}
	if ver {
		p.Version = "1.0"
	}
	p.CompletionOptions.DisableDefaultCmd = disable
	for i := 0; i < n; i++ {
		p.AddCommand(&hcobra.Command{Use: string(rune('a' + i)), Run: func(*hcobra.Command, []string) {}})
	}
	return &ldTree{
		add: func(s string) { p.AddCommand(&hcobra.Command{Use: s, Run: func(*hcobra.Command, []string) {}}) },
		remove0: func() {
			if cs := p.Commands(); len(cs) > 0 {
				p.RemoveCommand(cs[0])
			}
		},
		reset: p.ResetCommands,
		copyAdd: func() string {
			cp := *p
			p.AddCommand(&hcobra.Command{Use: "mine"})
			cp.AddCommand(&hcobra.Command{Use: "theirs"})
			return names(p.Commands()) + "/" + names(cp.Commands())
		},
		names: func() string { return names(p.Commands()) },
		find: func(a []string) string {
			c, rest, err := p.Find(a)
			return fmt.Sprint(c.Name(), rest, err)
		},
		pads: func() string {
			return fmt.Sprint(p.CommandPathPadding(), p.UsagePadding(), p.NamePadding())
		},
		exec: func(a []string) string {
			var b bytes.Buffer
			p.SetOut(&b)
			p.SetErr(&b)
			p.SetArgs(a)
			err := p.Execute()
			return b.String() + fmt.Sprint(err)
		},
		sorting: func(on bool) { hcobra.EnableCommandSorting = on },
	}
}

// Every sequence of up to three operations after a started Execute leaves the
// tree as upstream's does (the lazy default commands of S4, #28 and #30).
func TestLazyDefaultCommandsSequences(t *testing.T) {
	defer func() { ucobra.EnableCommandSorting = true; hcobra.EnableCommandSorting = true }()
	ops := []string{"add", "remove0", "reset", "copyAdd", "names", "find-help", "find-completion", "unsorted", "sorted", "exec-help"}
	do := func(tr *ldTree, op string) string {
		switch op {
		case "add":
			tr.add("z")
		case "remove0":
			tr.remove0()
		case "reset":
			tr.reset()
		case "copyAdd":
			return tr.copyAdd()
		case "names":
			return tr.names()
		case "find-help":
			return tr.find([]string{"help"})
		case "find-completion":
			return tr.find([]string{"completion"})
		case "unsorted":
			tr.sorting(false)
		case "sorted":
			tr.sorting(true)
		case "exec-help":
			return tr.exec([]string{"--help"})
		}
		return ""
	}
	starts := [][]string{nil, {"a"}, {"--version"}, {"help"}, {"help", "a"}, {"completion"}, {"completion", "bash"},
		{"__complete", "a"}, {"--help"}, {"nope"}}
	for _, n := range []int{0, 1, 3} {
		for _, disable := range []bool{false, true} {
			for _, st := range starts {
				var seqs [][]string
				seqs = append(seqs, nil)
				for _, a := range ops {
					seqs = append(seqs, []string{a})
					for _, b := range ops {
						seqs = append(seqs, []string{a, b})
						for _, c := range ops {
							seqs = append(seqs, []string{a, b, c})
						}
					}
				}
				for _, seq := range seqs {
					u, h := ldUp(n, disable, true), ldHam(n, disable, true)
					ucobra.EnableCommandSorting, hcobra.EnableCommandSorting = true, true
					uo, ho := u.exec(st), h.exec(st)
					if uo != ho {
						t.Fatalf("n=%d dis=%v start=%v: output differs\nupstream %q\nhamadryad %q", n, disable, st, uo, ho)
					}
					var ul, hl []string
					for _, op := range seq {
						ul = append(ul, do(u, op))
						hl = append(hl, do(h, op))
					}
					ul = append(ul, u.names(), u.pads(), u.exec([]string{"--help"}))
					hl = append(hl, h.names(), h.pads(), h.exec([]string{"--help"}))
					us, hs := strings.Join(ul, "|"), strings.Join(hl, "|")
					if us != hs {
						t.Fatalf("n=%d dis=%v start=%v seq=%v\nupstream  %q\nhamadryad %q", n, disable, st, seq, us, hs)
					}
				}
			}
		}
	}
}

// The legacy paths stay equal to upstream: prefix matching, case folding,
// TraverseChildren, and a second Execute on the same tree.
func TestLazyDefaultCommandsModes(t *testing.T) {
	defer func() {
		ucobra.EnablePrefixMatching, hcobra.EnablePrefixMatching = false, false
		ucobra.EnableCaseInsensitive, hcobra.EnableCaseInsensitive = false, false
	}()
	for _, mode := range []string{"prefix", "fold", "traverse", "twice"} {
		for _, st := range [][]string{nil, {"comp"}, {"COMPLETION", "bash"}, {"hel", "a"}, {"__complete", "a"}, {"--version"}} {
			u, h := ldUp(2, false, true), ldHam(2, false, true)
			ucobra.EnablePrefixMatching, hcobra.EnablePrefixMatching = mode == "prefix", mode == "prefix"
			ucobra.EnableCaseInsensitive, hcobra.EnableCaseInsensitive = mode == "fold", mode == "fold"
			uo, ho := u.exec(st), h.exec(st)
			if mode == "twice" {
				uo += u.exec([]string{"completion", "zsh"})
				ho += h.exec([]string{"completion", "zsh"})
			}
			if uo != ho || u.names() != h.names() || u.pads() != h.pads() {
				t.Errorf("mode=%s start=%v:\nupstream  %q %s\nhamadryad %q %s", mode, st, uo, u.names(), ho, h.names())
			}
		}
	}
}

// A user command named help, or none besides help, keeps upstream's tree.
func TestLazyDefaultCommandsUserHelp(t *testing.T) {
	for _, n := range []int{0, 1} {
		u, h := ldUp(n, false, false), ldHam(n, false, false)
		u.add("help")
		h.add("help")
		for _, st := range [][]string{nil, {"help"}, {"completion"}, {"--help"}} {
			if a, b := u.exec(st), h.exec(st); a != b {
				t.Errorf("n=%d start=%v:\nupstream  %q\nhamadryad %q", n, st, a, b)
			}
		}
		if u.names() != h.names() || u.pads() != h.pads() {
			t.Errorf("n=%d: %s vs %s", n, u.names(), h.names())
		}
	}
}
