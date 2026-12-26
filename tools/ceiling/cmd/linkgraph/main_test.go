package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func execute(args ...string) (string, error) {
	var out bytes.Buffer
	c := RootCmd()
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(io.Discard)
	err := c.Execute()
	return out.String(), err
}

func write(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCommands(t *testing.T) {
	dump := write(t, "_ -> a\na -> b <ReflectMethod>\n")
	for _, tc := range []struct {
		args []string
		want string // "" means an error is expected
	}{
		{[]string{"deps", "reflect", dump}, "1 ReflectMethod symbol(s)\nb\n  _\n  -> a\n  -> b\n"},
		{[]string{"deps", "chain", dump, "b"}, "_\n-> a\n-> b\n"},
		{[]string{"deps", "chain", dump, "zz"}, ""},
		{[]string{"deps", "reflect", write(t, "not a dump\n")}, ""},
		{[]string{"init", "report", write(t, "init x @1 ms, 0 ms clock, 8 bytes, 1 allocs\n")}, "total 1 packages 8 bytes 1 allocs\n"},
		{[]string{"init", "report", write(t, "nothing\n")}, ""},
		{[]string{"size", "diff", dump, dump}, ""},
		{[]string{"size", "table", dump}, ""},
		{[]string{"variants", "build"}, ""},
	} {
		got, err := execute(tc.args...)
		if (err != nil) != (tc.want == "") {
			t.Errorf("%q: err %v", tc.args, err)
		}
		if !strings.HasSuffix(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestSizeOfItself(t *testing.T) {
	old := goBuild
	defer func() { goBuild = old }()
	bin := filepath.Join(t.TempDir(), "bin")
	if err := old(".", ".", bin, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"size", "diff", bin, bin}, {"size", "table", bin}} {
		got, err := execute(args...)
		if err != nil || !strings.Contains(got, "total") {
			t.Errorf("%q: %v\n%s", args, err, got)
		}
	}
}
