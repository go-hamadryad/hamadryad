package oracle

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func groupTree() *cspec {
	return &cspec{
		use: "g", short: "flag groups", hooks: "R",
		pflags: []cflag{str("pa", "")},
		flags: []cflag{str("a", ""), str("b", ""), str("c", ""), str("d", ""), str("e", ""), str("loc", ""),
			str("f", ""), str("h", "")},
		together: groupsOf([]string{"a", "b"}, []string{"pa", "loc"}, []string{"f", "h", "a"}),
		mutex:    groupsOf([]string{"c", "d"}, []string{"c", "e"}),
		oneReq:   groupsOf([]string{"d", "e"}),
		subs:     cmds(&cspec{use: "child", hooks: "R", flags: []cflag{str("own", "")}}),
	}
}

func TestCobraFlagGroups(t *testing.T) {
	var av [][]string
	for _, flags := range [][]string{
		{}, {"--a", "1"}, {"--b", "1"}, {"--a", "1", "--b", "2"}, {"--c", "1"}, {"--d", "1"}, {"--e", "1"},
		{"--c", "1", "--d", "2"}, {"--c", "1", "--e", "2"}, {"--d", "1", "--e", "2"}, {"--c", "1", "--d", "2", "--e", "3"},
		{"--pa", "1"}, {"--loc", "1"}, {"--pa", "1", "--loc", "2"}, {"--f", "1"}, {"--f", "1", "--h", "2"},
		{"--f", "1", "--h", "2", "--a", "3", "--b", "4"}, {"--a", "1", "--b", "2", "--d", "3"},
	} {
		av = append(av, flags, append([]string{"child"}, flags...), append([]string{"child", "--pa", "1"}, flags...))
	}
	// completion with each flag group state
	for _, prefix := range [][]string{
		{}, {"--a", "1"}, {"--b", "1"}, {"--c", "1"}, {"--d", "1"}, {"--e", "1"}, {"--c", "1", "--d", "2"},
		{"--a", "1", "--b", "2"}, {"--f", "1"}, {"--pa", "1"}, {"--d", "1", "--a", "2"},
	} {
		for _, tail := range []string{"", "--", "--a", "-"} {
			av = append(av, append(append([]string{"__complete"}, prefix...), tail))
			av = append(av, append(append([]string{"__complete", "child"}, prefix...), tail))
		}
	}
	for _, a := range av {
		want, got := urun(groupTree(), a), orun(groupTree(), a)
		if want != got {
			t.Errorf("%v: output differs\n--- upstream\n%s\n--- ours\n%s", a, want, got)
		}
	}
	// the groups on a command that does not parse flags are not validated
	raw := func() *cspec {
		g := groupTree()
		g.noFlagParse = true
		return g
	}
	for _, a := range [][]string{{"--a", "1"}, {}, {"__complete", "--a", "1", ""}, {"__complete", ""}} {
		want, got := urun(raw(), a), orun(raw(), a)
		if want != got {
			t.Errorf("raw %v: output differs\n--- upstream\n%s\n--- ours\n%s", a, want, got)
		}
	}
}

// A group naming a flag the command lacks panics, with the same message.
func TestCobraFlagGroupPanics(t *testing.T) {
	recov := func(f func()) (v string) {
		defer func() { v = fmt.Sprint(recover()) }()
		f()
		return "no panic"
	}
	for _, name := range []string{"together", "one", "mutex"} {
		u := &upstream.Command{Use: "x"}
		o := &ours.Command{Use: "x"}
		u.Flags().String("a", "", "")
		o.Flags().String("a", "", "")
		var want, got string
		switch name {
		case "together":
			want = recov(func() { u.MarkFlagsRequiredTogether("a", "nosuch") })
			got = recov(func() { o.MarkFlagsRequiredTogether("a", "nosuch") })
		case "one":
			want = recov(func() { u.MarkFlagsOneRequired("a", "nosuch") })
			got = recov(func() { o.MarkFlagsOneRequired("a", "nosuch") })
		case "mutex":
			want = recov(func() { u.MarkFlagsMutuallyExclusive("a", "nosuch") })
			got = recov(func() { o.MarkFlagsMutuallyExclusive("a", "nosuch") })
		}
		if want == "no panic" || want != got {
			t.Errorf("%s: upstream %q, ours %q", name, want, got)
		}
	}
}

// Gt and Eq are exported template helpers.
func TestCobraGtEq(t *testing.T) {
	vals := []interface{}{0, 1, -1, int8(2), int64(3), uint(4), uint8(5), uint64(6), 1.5, float32(2.5), "a", "b", "", true, nil, []int{1}, struct{}{}}
	try := func(f func() bool) (r string) {
		defer func() {
			if e := recover(); e != nil {
				r = fmt.Sprint("panic ", e)
			}
		}()
		return fmt.Sprint(f())
	}
	for _, a := range vals {
		for _, b := range vals {
			if w, g := try(func() bool { return upstream.Gt(a, b) }), try(func() bool { return ours.Gt(a, b) }); w != g {
				t.Errorf("Gt(%#v, %#v): upstream %s, ours %s", a, b, w, g)
			}
			if w, g := try(func() bool { return upstream.Eq(a, b) }), try(func() bool { return ours.Eq(a, b) }); w != g {
				t.Errorf("Eq(%#v, %#v): upstream %s, ours %s", a, b, w, g)
			}
		}
	}
}

// CheckErr exits 1 after printing "Error: ..." on a non-nil value and does
// nothing on nil. It runs in a child process: the test binary re-executes itself.
func TestCobraCheckErr(t *testing.T) {
	if mode := os.Getenv("COBRA_CHECKERR_CHILD"); mode != "" {
		var msg interface{}
		if mode != "nil" {
			msg = fmt.Errorf("bad %s", mode)
		}
		if strings.HasPrefix(os.Getenv("COBRA_CHECKERR_PKG"), "ours") {
			ours.CheckErr(msg)
		} else {
			upstream.CheckErr(msg)
		}
		fmt.Print("survived")
		os.Exit(0)
	}
	for _, mode := range []string{"nil", "thing"} {
		var res [2]string
		for i, pkg := range []string{"upstream", "ours"} {
			cmd := exec.Command(os.Args[0], "-test.run=^TestCobraCheckErr$")
			cmd.Env = append(os.Environ(), "COBRA_CHECKERR_CHILD="+mode, "COBRA_CHECKERR_PKG="+pkg)
			out, err := cmd.CombinedOutput()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			}
			res[i] = fmt.Sprintf("exit=%d out=%q", code, out)
		}
		if res[0] != res[1] {
			t.Errorf("CheckErr(%s): upstream %s, ours %s", mode, res[0], res[1])
		}
		if mode == "thing" && !strings.Contains(res[1], "exit=1") {
			t.Errorf("CheckErr(thing) did not exit 1: %s", res[1])
		}
	}
}
