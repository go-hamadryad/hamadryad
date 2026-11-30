package oracle

// Without SetArgs a command reads os.Args[1:], except under a test binary
// named cobra.test, where it reads nothing.

import (
	"fmt"
	"os"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

func TestCobraOSArgs(t *testing.T) {
	saved := os.Args
	defer func() { os.Args = saved }()
	for _, args := range [][]string{
		{"app", "sub", "x"}, {"/some/dir/cobra.test", "sub", "x"}, {"app"}, {"app", "--help"}, {"/x/other.test", "sub", "--flag", "v"},
	} {
		os.Args = args
		var ub, ob strings.Builder
		u := &upstream.Command{Use: "app", Run: func(_ *upstream.Command, a []string) { fmt.Fprintf(&ub, "root%v", a) }}
		us := &upstream.Command{Use: "sub", Run: func(c *upstream.Command, a []string) { fmt.Fprintf(&ub, "sub%v", a) }}
		us.Flags().String("flag", "", "f")
		u.AddCommand(us)
		o := &ours.Command{Use: "app", Run: func(_ *ours.Command, a []string) { fmt.Fprintf(&ob, "root%v", a) }}
		os2 := &ours.Command{Use: "sub", Run: func(c *ours.Command, a []string) { fmt.Fprintf(&ob, "sub%v", a) }}
		os2.Flags().String("flag", "", "f")
		o.AddCommand(os2)
		u.SetOut(&ub)
		o.SetOut(&ob)
		ue, oe := u.Execute(), o.Execute()
		if fmt.Sprint(ue) != fmt.Sprint(oe) || ub.String() != ob.String() {
			t.Errorf("%v: upstream %q (%v), ours %q (%v)", args, ub.String(), ue, ob.String(), oe)
		}
	}
	os.Args = []string{"app", "sub", "x"}
	var b strings.Builder
	u := &upstream.Command{Use: "app", Run: func(_ *upstream.Command, a []string) {}}
	u.AddCommand(&upstream.Command{Use: "sub", Run: func(_ *upstream.Command, a []string) { fmt.Fprintf(&b, "sub%v", a) }})
	_ = u.Execute()
	if b.String() != "sub[x]" {
		t.Errorf("the control did not reach the subcommand: %q", b.String())
	}
}
