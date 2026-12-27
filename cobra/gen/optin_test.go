package gen

import (
	"go/format"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/cobra"
)

// The recorded reason is one comment line of the header and is read back.
func TestRecordReasonIsOneCommentLine(t *testing.T) {
	src, err := Source(&cobra.Prebuilt{Format: 1}, "main", HamadryadPath, optIn)
	if err != nil {
		t.Fatal(err)
	}
	const reason = "the route without tags cannot be resolved"
	// The parenthesis quotes the go command: several lines and a machine path.
	got := recordReason(src, reason+" (go list failed:\n/home/u/mod/a.go:1: bad)")
	if !strings.Contains(string(got), "DO NOT EDIT.\n//\n"+reasonPrefix+reason+"\n\n//go:build hamadryad\n") {
		t.Fatalf("header:\n%s", got)
	}
	if _, err := format.Source(got); err != nil {
		t.Fatalf("not Go: %v\n%s", err, got)
	}
	if opted, why := OptInNotice(got); !opted || why != reason {
		t.Fatalf("read back %v %q", opted, why)
	}
}

func TestRecordReasonWithoutOne(t *testing.T) {
	const src = "// h\n\n//go:build !hamadryad_notables\n\npackage main\n"
	if got := recordReason([]byte(src), ""); string(got) != src {
		t.Fatalf("changed: %q", got)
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
