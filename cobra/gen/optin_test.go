package gen

import (
	"go/format"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/cobra"
)

// The reason comes from the go command: several lines, the machine's paths. It
// must stay one comment line, never code, and name no directory of this machine.
func TestRecordReasonIsOneCommentLine(t *testing.T) {
	src, err := Source(&cobra.Prebuilt{Format: 1}, "main", HamadryadPath, optIn)
	if err != nil {
		t.Fatal(err)
	}
	got := recordReason(src, "go list failed:\n/home/u/mod/a.go:1: bad\r\nfunc init() {}\xff", "/home/u/mod")
	const want = "// Opt-in (-tags hamadryad) because go list failed: ./a.go:1: bad func init() {}?\n"
	if !strings.Contains(string(got), "DO NOT EDIT.\n//\n"+want+"\n//go:build hamadryad\n") {
		t.Fatalf("header:\n%s", got)
	}
	if _, err := format.Source(got); err != nil {
		t.Fatalf("not Go: %v\n%s", err, got)
	}
	if opted, why := OptInNotice(got); !opted || why != "go list failed: ./a.go:1: bad func init() {}?" {
		t.Fatalf("read back %v %q", opted, why)
	}
}

func TestRecordReasonWithoutOne(t *testing.T) {
	const src = "// h\n\n//go:build !hamadryad_notables\n\npackage main\n"
	if got := recordReason([]byte(src), "", "/m"); string(got) != src {
		t.Fatalf("changed: %q", got)
	}
	// No module root: the reason is kept as it is.
	if got := recordReason([]byte(src), "a b", ""); !strings.Contains(string(got), reasonPrefix+"a b\n") {
		t.Fatalf("got %q", got)
	}
}

func TestOptInNotice(t *testing.T) {
	for _, tc := range []struct {
		src   string
		opted bool
		why   string
	}{
		{"", false, ""},
		{"//go:build !hamadryad_notables\n\npackage main\n", false, ""},
		{"//go:build hamadryad\n\npackage main\n", true, ""},
		// Only the header counts, not what follows the package clause.
		{"// h\n\npackage main\n//go:build hamadryad\n" + reasonPrefix + "x\n", false, ""},
	} {
		if opted, why := OptInNotice([]byte(tc.src)); opted != tc.opted || why != tc.why {
			t.Errorf("%q: %v %q", tc.src, opted, why)
		}
	}
}
