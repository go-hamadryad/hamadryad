package pflag

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// recoverTo runs fn and turns a panic into a test error, so that a missing
// guard (which usually shows up as a panic) is an assertion, not a crash.
func recoverTo(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: panic: %v", what, r)
		}
	}()
	fn()
}

// panics reports what fn panicked with, or nil.
func panics(fn func()) (v any) {
	defer func() { v = recover() }()
	fn()
	return nil
}

func quiet() *FlagSet {
	fs := NewFlagSet("t", ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func capture() (*FlagSet, *bytes.Buffer) {
	var b bytes.Buffer
	fs := NewFlagSet("t", ContinueOnError)
	fs.SetOutput(&b)
	return fs, &b
}

// errText is err.Error(), or "<nil>".
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func wantErr(t *testing.T, what string, err error, want string) {
	t.Helper()
	if got := errText(err); got != want {
		t.Errorf("%s: error %q, want %q", what, got, want)
	}
}

func wantStrings(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if g, w := fmt.Sprintf("%q", got), fmt.Sprintf("%q", want); g != w {
		t.Errorf("%s = %s, want %s", what, g, w)
	}
}

func names(fs *FlagSet, visit func(func(*Flag))) string {
	var n []string
	visit(func(f *Flag) { n = append(n, f.Name) })
	return strings.Join(n, ",")
}

// plainValue is a Value that is not a boolean flag.
type plainValue struct{ s string }

func (v *plainValue) String() string     { return v.s }
func (v *plainValue) Set(s string) error { v.s = s; return nil }
func (v *plainValue) Type() string       { return "plain" }

// failValue refuses everything with err.
type failValue struct{ err error }

func (v *failValue) String() string   { return "" }
func (v *failValue) Set(string) error { return v.err }
func (v *failValue) Type() string     { return "fail" }

// boolishValue is a custom boolean flag.
type boolishValue struct{ plainValue }

func (*boolishValue) IsBoolFlag() bool { return true }

// notBoolValue implements IsBoolFlag but answers false.
type notBoolValue struct{ plainValue }

func (*notBoolValue) IsBoolFlag() bool { return false }

var errBoom = errors.New("boom")
