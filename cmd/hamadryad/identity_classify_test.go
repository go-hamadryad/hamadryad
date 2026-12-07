package main

import "testing"

func TestFileIDUnsupportedClassification(t *testing.T) {
	for _, c := range []struct {
		code uintptr
		want bool
		name string
	}{
		{1, true, "ERROR_INVALID_FUNCTION"},
		{50, true, "ERROR_NOT_SUPPORTED"},
		{87, true, "ERROR_INVALID_PARAMETER"},
		{127, true, "ERROR_PROC_NOT_FOUND"},
		{0, false, "no error"},
		{5, false, "ERROR_ACCESS_DENIED"},
		{32, false, "ERROR_SHARING_VIOLATION"},
		{21, false, "ERROR_NOT_READY"},
		{59, false, "ERROR_UNEXP_NET_ERR"},
		{1117, false, "ERROR_IO_DEVICE"},
	} {
		if got := fileIDUnsupported(c.code); got != c.want {
			t.Errorf("%s (%d): got %v, want %v", c.name, c.code, got, c.want)
		}
	}
}
