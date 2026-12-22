package main

import (
	"bytes"
	"strings"
	"testing"
)

func run(args ...string) (string, error) {
	var out bytes.Buffer
	c := RootCmd()
	c.SetOut(&out)
	c.SetErr(&out)
	c.SetArgs(args)
	err := c.Execute()
	return out.String(), err
}

// TestVersionNeedsNoInput asserts both sides of the Args check: --version is
// accepted without an INPUT, and everything else still needs exactly one. The
// same file is in fwimg/ham.
func TestVersionNeedsNoInput(t *testing.T) {
	out, err := run("--version")
	if err != nil || !strings.HasPrefix(out, "fwimg ") {
		t.Errorf("--version: got %q, %v", out, err)
	}
	if _, err := run(); err == nil {
		t.Error("no INPUT must be refused")
	}
	if _, err := run("a", "b"); err == nil {
		t.Error("two INPUTs must be refused")
	}
}
