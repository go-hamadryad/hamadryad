package main

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// A bare system error (Windows: "The system cannot find the file specified.")
// gets the directory named; an error that already names it is left alone; a
// success passes through.
func TestNameIdentityFailure(t *testing.T) {
	f := nameIdentityFailure("D:/missing")
	bare := errors.New("The system cannot find the file specified.")
	if id, err := f("", bare); id != "" || err == nil || !strings.Contains(err.Error(), "D:/missing") || !errors.Is(err, bare) {
		t.Fatalf("a bare error must name the directory and wrap it: %q, %v", id, err)
	}
	named := &fs.PathError{Op: "stat", Path: "D:/missing", Err: fs.ErrNotExist}
	if _, err := f("", named); err != error(named) {
		t.Fatalf("an error naming the directory must pass unchanged: %v", err)
	}
	if id, err := f("7-9", nil); id != "7-9" || err != nil {
		t.Fatalf("a success must pass through: %q, %v", id, err)
	}
	if _, err := namedIdentity(t.TempDir() + "/nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("namedIdentity of a missing directory: %v", err)
	}
}
