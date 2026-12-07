package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"
)

func TestParseSpec(t *testing.T) {
	s, err := parseSpec("c=bin/x --a b")
	if err != nil || s.name != "c" || len(s.argv) != 3 || s.argv[2] != "b" {
		t.Fatalf("got %+v, %v", s, err)
	}
	for _, bad := range []string{"nope", "=x", "n="} {
		if _, err := parseSpec(bad); err == nil {
			t.Errorf("parseSpec(%q) accepted", bad)
		}
	}
}

// Every command must take every position equally often over n rounds.
func TestOrderRotates(t *testing.T) {
	const n = 4
	count := [n][n]int{}
	for r := 0; r < n; r++ {
		o := order(n, r)
		for pos, c := range o {
			count[c][pos]++
		}
	}
	for c := range count {
		for pos := range count[c] {
			if count[c][pos] != 1 {
				t.Fatalf("command %d at position %d: %d times", c, pos, count[c][pos])
			}
		}
	}
}

func TestSummarize(t *testing.T) {
	d := []time.Duration{5, 1, 3, 2, 4}
	s := summarize("x", d)
	if s.median != 3 || s.p10 != 1 || s.p90 != 5 {
		t.Fatalf("got %+v", s)
	}
	if e := summarize("y", []time.Duration{1, 2, 3, 4}); e.median != 2 {
		t.Fatalf("even median = %v, want 2 (integer mean of 2 and 3)", e.median)
	}
	if d[0] != 5 {
		t.Fatal("summarize reordered its input")
	}
}

func TestRunsCommands(t *testing.T) {
	got, err := run(t, "--rounds", "3", "--warmup", "1", "a=go version", "b=go version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "| a |") || !strings.Contains(got, "| b |") || !strings.Contains(got, "3 interleaved rounds") {
		t.Fatalf("table:\n%s", got)
	}
}

// run executes the command line; a panic is reported as a failed assertion,
// so a removed guard shows as "accepted" or "panicked", never as luck.
func run(t *testing.T, args ...string) (out string, err error) {
	t.Helper()
	root := RootCmd()
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("panicked on %v: %v", args, r)
		}
	}()
	err = root.Execute()
	return buf.String(), err
}

func TestRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string // a message of our own; "" when the OS words the error
		is   error  // matched with errors.Is, not by the OS's text
	}{
		"zero rounds": {[]string{"--rounds", "0", "a=go version"}, "at least 1", nil},
		"bad spec":    {[]string{"--rounds", "1", "--warmup", "0", "nospec"}, "want name=path", nil},
		"bad summary": {[]string{"--rounds", "1", "--warmup", "0", "--summary", "/nonexistent-dir/x/s.md", "a=go version"}, "", fs.ErrNotExist},
	} {
		out, err := run(t, tc.args...)
		if err == nil {
			t.Errorf("%s: accepted, output %q", name, out)
		} else if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %q does not say %q", name, err, tc.want)
		} else if tc.is != nil && !errors.Is(err, tc.is) {
			t.Errorf("%s: error %q is not %v", name, err, tc.is)
		}
	}
}

func TestSummaryAppends(t *testing.T) {
	p := t.TempDir() + "/s.md"
	for i := 0; i < 2; i++ {
		if _, err := run(t, "--rounds", "1", "--warmup", "0", "--summary", p, "a=go version"); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "### startbench"); n != 2 {
		t.Fatalf("summary holds %d tables, want 2 (append, not truncate)", n)
	}
}

func TestMissingProgramFails(t *testing.T) {
	_, err := run(t, "--rounds", "1", "--warmup", "0", "x=/nonexistent/program")
	if err == nil || !strings.HasPrefix(err.Error(), "x: ") {
		t.Fatalf("a command that cannot start: error %v, want one naming x", err)
	}
}
