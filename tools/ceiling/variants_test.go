package ceiling

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/tools/ceiling/internal/linkgraph"
)

// TestVariantsMatchHam builds every variant of design/link-graph.md and
// requires each pilot to answer every ceiling case exactly as ham does: same
// standard output, standard error and exit status. A variant that answered
// differently would be measuring less work, not a smaller link.
func TestVariantsMatchHam(t *testing.T) {
	out := t.TempDir()
	want := map[string]string{}
	for _, v := range linkgraph.Variants() {
		dir, err := linkgraph.Generate("../..", filepath.Join(out, v.Name), v)
		if err != nil {
			t.Fatal(err)
		}
		for pilot, list := range cases {
			bin := filepath.Join(out, v.Name+"-"+pilot)
			buildIn(t, dir, "./"+pilot+"/ham", bin)
			if v.Name == "ham" {
				want[pilot] = bin
				continue
			}
			for _, args := range list {
				if got, w := run(t, bin, args), run(t, want[pilot], args); got != w {
					t.Errorf("%s %s %q:\n got %+v\nwant %+v", v.Name, pilot, strings.Join(args, " "), got, w)
				}
			}
		}
	}
}
