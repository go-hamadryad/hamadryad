package oracle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// mallocsBeforeMain builds ./testdata/<dir> and returns the minimum of 3 runs
// of runtime.MemStats.Mallocs read at the start of main (allocation counts are
// exact; the minimum removes runtime noise such as a GC worker).
func mallocsBeforeMain(t *testing.T, dir string) uint64 {
	t.Helper()
	exe := filepath.Join(t.TempDir(), dir)
	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/"+dir).CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", dir, err, out)
	}
	best := ^uint64(0)
	for i := 0; i < 3; i++ {
		cmd := exec.Command(exe)
		cmd.Env = append(os.Environ(), "GOMAXPROCS=1", "GOGC=off")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("run %s: %v", dir, err)
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
		if err != nil {
			t.Fatalf("%s printed %q", dir, out)
		}
		best = min(best, n)
	}
	return best
}

// Init-time allocations: linking flagtypes with a 20-choice package-level
// table must add nothing before main, unlike a package-level enumflag map.
func TestInitTimeAllocs(t *testing.T) {
	base := mallocsBeforeMain(t, "initbase")
	ft := mallocsBeforeMain(t, "initflagtypes")
	cb := mallocsBeforeMain(t, "initcobra")
	ef := mallocsBeforeMain(t, "initenumflag")
	t.Logf("mallocs before main: base %d | flagtypes (20-choice table) %d (+%d) | cobra only %d (+%d) | cobra+enumflag (20-entry map) %d (+%d over cobra)",
		base, ft, int64(ft)-int64(base), cb, int64(cb)-int64(base), ef, int64(ef)-int64(cb))
	if ft != base {
		t.Errorf("flagtypes adds %d allocations before main", int64(ft)-int64(base))
	}
}
