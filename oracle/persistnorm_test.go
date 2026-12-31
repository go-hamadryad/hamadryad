package oracle

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"strings"
	"testing"

	ourcobra "github.com/go-hamadryad/hamadryad/cobra"
	ours "github.com/go-hamadryad/hamadryad/pflag"
	upcobra "github.com/spf13/cobra"
	upstream "github.com/spf13/pflag"
)

// normCommand is the part of a Command the normalize scripts use.
type normCommand[N ~string, F any, S any, C any] interface {
	Flags() S
	PersistentFlags() S
	LocalFlags() S
	InheritedFlags() S
	NonInheritedFlags() S
	Flag(string) *F
	SetGlobalNormalizationFunc(func(S, string) N)
	ResetFlags()
	AddCommand(...C)
	SetArgs([]string)
	SetOut(io.Writer)
	SetErr(io.Writer)
	Execute() error
	UsageString() string
	MarkPersistentFlagRequired(string) error
}

var normFuncs = []func(string) string{
	func(s string) string { return strings.ReplaceAll(s, "_", "-") },
	func(s string) string { return strings.ReplaceAll(s, "-", "_") },
	strings.ToLower,
	func(s string) string { return s },
	func(s string) string {
		if s == "a-b" {
			return "c"
		}
		return s
	},
}

// normScript builds root > mid > leaf from random steps that define flags and
// set normalize functions, executes it four times, and returns what a caller
// sees.
func normScript[N ~string, F any, S renameSet[N, F, S], C normCommand[N, F, S, C]](seed int64, newCmd func(string, io.Writer) C, show func(*F) string) string {
	r := rand.New(rand.NewSource(seed))
	var log strings.Builder
	cmds := []C{newCmd("root", &log), newCmd("mid", &log), newCmd("leaf", &log)}
	for _, c := range cmds {
		c.SetOut(&log)
		c.SetErr(&log)
	}
	see := func(f *F) string {
		if f == nil {
			return "nil"
		}
		return show(f)
	}
	try := func(what string, fn func() string) {
		defer func() {
			if p := recover(); p != nil {
				fmt.Fprintf(&log, "%s: PANIC %v\n", what, p)
			}
		}()
		fmt.Fprintf(&log, "%s: %s\n", what, fn())
	}
	extra := []int{0, 1, 5, 8, 10, 25}[r.Intn(6)]
	pick := func() string {
		if r.Intn(3) == 0 {
			return fmt.Sprintf("p_%02d", r.Intn(extra+1))
		}
		return []string{"a_b", "a-b", "A-b", "c", "C", "d"}[r.Intn(6)]
	}
	fill := cmds[r.Intn(3)]
	for i := range extra {
		fill.PersistentFlags().StringP(fmt.Sprintf("p_%02d", i), "", "", fmt.Sprint("extra ", i))
	}
	linked := [2]bool{}
	link := func(i int) {
		if !linked[i] {
			linked[i] = true
			try("link", func() string { cmds[i].AddCommand(cmds[i+1]); return "ok" })
		}
	}
	for step := range 4 + r.Intn(12) {
		c, name, fn := cmds[r.Intn(3)], pick(), normFuncs[r.Intn(len(normFuncs))]
		norm := func(_ S, s string) N { return N(fn(s)) }
		short := ""
		if r.Intn(4) == 0 {
			short = string(rune('p' + r.Intn(8)))
		}
		switch r.Intn(11) {
		case 0, 1, 2:
			try("persistent "+name, func() string { c.PersistentFlags().StringP(name, short, "", fmt.Sprint("step ", step)); return "ok" })
		case 3:
			try("local "+name, func() string { c.Flags().StringP(name, "", "", fmt.Sprint("step ", step)); return "ok" })
		case 4, 5:
			try("global", func() string { c.SetGlobalNormalizationFunc(norm); return "ok" })
		case 6:
			try("flags", func() string { c.Flags().SetNormalizeFunc(norm); return "ok" })
		case 7:
			try("persistent flags", func() string { c.PersistentFlags().SetNormalizeFunc(norm); return "ok" })
		case 8:
			try("required "+name, func() string { return fmt.Sprint(c.MarkPersistentFlagRequired(name)) })
		case 9:
			link(r.Intn(2))
		case 10:
			// new flag sets, but the global function stays
			c.ResetFlags()
		}
	}
	link(0)
	link(1)
	for range 4 {
		args := [][]string{{}, {"mid"}, {"mid", "leaf"}, {"--help"}}[r.Intn(4)]
		for range r.Intn(3) {
			args = append(args[:len(args):len(args)], "--"+pick()+"=v")
		}
		cmds[0].SetArgs(args)
		try(fmt.Sprint("execute ", args), func() string { return fmt.Sprint(cmds[0].Execute()) })
	}
	for _, c := range cmds {
		try("end", func() string {
			for _, s := range []S{c.Flags(), c.PersistentFlags(), c.LocalFlags(), c.InheritedFlags(), c.NonInheritedFlags()} {
				s.VisitAll(func(f *F) { log.WriteString(" " + see(f)) })
				for _, name := range []string{"a_b", "a-b", "c", "p_00", "p-00"} {
					fmt.Fprintf(&log, " %s=%s,%v,%s", name, see(s.Lookup(name)), s.Changed(name), see(c.Flag(name)))
				}
				log.WriteString("\n")
			}
			return c.UsageString()
		})
	}
	return log.String()
}

// TestNormalizedCommandFlags compares command trees whose flags a normalize
// function renames. How often cobra merges the persistent flags before it runs
// a command shows in their names. Upstream ranges over maps, so a few scripts
// have several outcomes there; ours must be one of them.
func TestNormalizedCommandFlags(t *testing.T) {
	// pflag prints each "flag redefined" on stderr before it panics
	stderr := os.Stderr
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = null
	defer func() { os.Stderr = stderr; null.Close() }()

	up := func(seed int64) string {
		return normScript(seed, func(use string, w io.Writer) *upcobra.Command {
			return &upcobra.Command{Use: use, Run: func(c *upcobra.Command, args []string) { fmt.Fprintln(w, "run", use, args) }}
		}, func(f *upstream.Flag) string { return f.Name + "/" + f.Usage })
	}
	failed := 0
	for seed := range int64(3000) {
		got := normScript(seed, func(use string, w io.Writer) *ourcobra.Command {
			return &ourcobra.Command{Use: use, Run: func(c *ourcobra.Command, args []string) { fmt.Fprintln(w, "run", use, args) }}
		}, func(f *ours.Flag) string { return f.Name + "/" + f.Usage })
		want := up(seed)
		for try := 0; got != want && try < 60; try++ {
			want = up(seed)
		}
		if got == want {
			continue
		}
		if failed++; failed > 3 {
			continue
		}
		g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := range min(len(g), len(w)) {
			if g[i] != w[i] {
				t.Errorf("seed %d, line %d after %q:\n ours     %s\n upstream %s", seed, i, w[max(i-1, 0)], g[i], w[i])
				break
			}
		}
	}
	if failed > 0 {
		t.Errorf("%d scripts of 3000 differ from upstream", failed)
	}
}
