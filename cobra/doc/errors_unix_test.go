//go:build unix

package doc

// Error paths of the generators, which upstream's tests do not reach: a file
// that cannot be created, a write that fails (RLIMIT_FSIZE of 0: the write
// returns EFBIG), a bad SOURCE_DATE_EPOCH, a failing io.Writer.

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/go-hamadryad/hamadryad/cobra"
)

const childEnv = "DOC_TEST_NO_FILE_WRITES"

// noFileWrites reports whether the caller is the child that runs the test body
// with RLIMIT_FSIZE at 0. The limit must never be set in the test binary that
// go test supervises: it writes its own test log, and that write would fail.
// So the first call re-executes the test binary on this one test; the parent
// checks the child's verdict and the caller returns when it gets false.
func noFileWrites(t *testing.T) bool {
	t.Helper()
	if os.Getenv(childEnv) == t.Name() {
		var old syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
			t.Skip(err)
		}
		signal.Ignore(syscall.SIGXFSZ)
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 0, Max: old.Max}); err != nil {
			t.Skip(err)
		}
		return true // the child exits with the test; the limit is never lifted
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child run failed: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("--- PASS: "+t.Name())) && !bytes.Contains(out, []byte("--- SKIP: "+t.Name())) {
		t.Fatalf("child did not run the test:\n%s", out)
	}
	return false
}

func errTree() (root, child *cobra.Command) {
	root = &cobra.Command{Use: "root", Short: "r", Run: func(*cobra.Command, []string) {}}
	child = &cobra.Command{Use: "sub", Short: "s", Run: func(*cobra.Command, []string) {}}
	root.AddCommand(child)
	return root, child
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("boom") }

type treeGen struct {
	name, ext string
	run       func(cmd *cobra.Command, dir string, prep func(string) string) error
}

func treeGens() []treeGen {
	id := func(s string) string { return s }
	id2 := func(n, r string) string { return n }
	return []treeGen{
		{"markdown", ".md", func(c *cobra.Command, d string, p func(string) string) error {
			return GenMarkdownTreeCustom(c, d, p, id)
		}},
		{"rest", ".rst", func(c *cobra.Command, d string, p func(string) string) error {
			return GenReSTTreeCustom(c, d, p, id2)
		}},
		{"yaml", ".yaml", func(c *cobra.Command, d string, p func(string) string) error {
			return GenYamlTreeCustom(c, d, p, id)
		}},
		{"man", ".1", func(c *cobra.Command, d string, p func(string) string) error {
			return GenManTree(c, &GenManHeader{Title: "T"}, d)
		}},
	}
}

func empty(string) string { return "" }

// A directory in the way of the child's file: the child fails, the parent
// would not, so a swallowed child error would show as success.
func TestErrChildFileCannotBeCreated(t *testing.T) {
	for _, g := range treeGens() {
		root, _ := errTree()
		dir := t.TempDir()
		name := "root_sub" + g.ext
		if g.name == "man" {
			name = "root-sub" + g.ext // GenManTree separates with a dash
		}
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		err := g.run(root, dir, empty)
		var pe *fs.PathError
		if !errors.As(err, &pe) || pe.Op != "open" {
			t.Errorf("%s: want an open error from the child, got %v", g.name, err)
		}
	}
}

// The same on a leaf: the create error itself, not the write on the nil file
// that would follow it.
func TestErrLeafFileCannotBeCreated(t *testing.T) {
	for _, g := range treeGens() {
		_, child := errTree()
		err := g.run(child, filepath.Join(t.TempDir(), "absent"), empty)
		var pe *fs.PathError
		if !errors.As(err, &pe) || pe.Op != "open" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: want an open ErrNotExist, got %v", g.name, err)
		}
	}
}

func TestErrBodyWriteFails(t *testing.T) {
	if !noFileWrites(t) {
		return
	}
	for _, g := range treeGens() {
		if g.name == "man" {
			continue // the man tree writes the body only: covered below
		}
		_, child := errTree()
		dir := t.TempDir()
		err := g.run(child, dir, empty)
		if !errors.Is(err, syscall.EFBIG) {
			t.Errorf("%s: want EFBIG from the body write, got %v", g.name, err)
		}
	}
}

// A failing prepender write must stop before the page is generated: the page
// generation adds the help flag to the command, so its absence is the witness.
func TestErrPrependerWriteFails(t *testing.T) {
	if !noFileWrites(t) {
		return
	}
	for _, g := range treeGens() {
		if g.name == "man" {
			continue
		}
		_, child := errTree()
		dir := t.TempDir()
		err := g.run(child, dir, func(string) string { return "header\n" })
		if !errors.Is(err, syscall.EFBIG) {
			t.Errorf("%s: want EFBIG from the prepender write, got %v", g.name, err)
		}
		if child.Flags().Lookup("help") != nil {
			t.Errorf("%s: the page was generated after the prepender write failed", g.name)
		}
	}
}

func TestErrManTreeWriteFails(t *testing.T) {
	if !noFileWrites(t) {
		return
	}
	_, child := errTree()
	dir := t.TempDir()
	if err := GenManTree(child, &GenManHeader{Title: "T"}, dir); !errors.Is(err, syscall.EFBIG) {
		t.Errorf("want EFBIG, got %v", err)
	}
}

func TestErrWriterFails(t *testing.T) {
	root, _ := errTree()
	for name, err := range map[string]error{
		"markdown": GenMarkdown(root, failWriter{}),
		"rest":     GenReST(root, failWriter{}),
		"yaml":     GenYaml(root, failWriter{}),
		"man":      GenMan(root, &GenManHeader{Title: "T"}, failWriter{}),
	} {
		if err == nil || err.Error() != "boom" {
			t.Errorf("%s: want the writer's error, got %v", name, err)
		}
	}
}

func TestErrSourceDateEpoch(t *testing.T) {
	root, _ := errTree()
	t.Setenv("SOURCE_DATE_EPOCH", "not-a-number")
	var b bytes.Buffer
	var err error
	func() {
		// Without the guard in GenMan the page is built on a header with no
		// date and the code panics: report that as a failed assertion.
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("GenMan went on past the header error and panicked: %v", r)
			}
		}()
		err = GenMan(root, nil, &b)
	}()
	if err == nil || !strings.Contains(err.Error(), "invalid SOURCE_DATE_EPOCH") {
		t.Fatalf("want an invalid SOURCE_DATE_EPOCH error, got %v", err)
	}
	if b.Len() != 0 {
		t.Errorf("a page was written despite the error")
	}
	// Through a tree too: the error comes back and no file is left for it.
	if err := GenManTree(root, nil, t.TempDir()); err == nil {
		t.Errorf("GenManTree: want the error")
	}

	t.Setenv("SOURCE_DATE_EPOCH", "0")
	b.Reset()
	if err := GenMan(root, nil, &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "Jan 1970") {
		t.Errorf("SOURCE_DATE_EPOCH=0 not honoured:\n%s", b.String())
	}
}

func TestManSkipsHiddenAndDeprecatedFlags(t *testing.T) {
	c := &cobra.Command{Use: "c", Short: "s", Run: func(*cobra.Command, []string) {}}
	c.Flags().String("shown", "", "visible flag")
	c.Flags().String("hid", "", "hidden flag")
	c.Flags().String("dep", "", "deprecated flag")
	c.Flags().String("both", "", "hidden and deprecated flag")
	_ = c.Flags().MarkHidden("hid")
	_ = c.Flags().MarkDeprecated("dep", "no")
	_ = c.Flags().MarkHidden("both")
	_ = c.Flags().MarkDeprecated("both", "no")
	var b bytes.Buffer
	if err := GenMan(c, &GenManHeader{Title: "T"}, &b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.Contains(out, "shown") {
		t.Errorf("visible flag missing:\n%s", out)
	}
	for _, n := range []string{"hid", "dep", "both"} {
		if strings.Contains(out, "--"+n) || strings.Contains(out, n+"\\-") {
			t.Errorf("flag %q should not be listed:\n%s", n, out)
		}
	}
}

// A leaf with a parent has a SEE ALSO section; a lone root has none.
func TestSeeAlsoOfLeafAndLoneRoot(t *testing.T) {
	root, child := errTree()
	var b bytes.Buffer
	if err := GenMarkdown(child, &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "### SEE ALSO") || !strings.Contains(b.String(), "[root]") {
		t.Errorf("leaf lacks its SEE ALSO:\n%s", b.String())
	}
	lone := &cobra.Command{Use: "lone", Short: "s", Run: func(*cobra.Command, []string) {}}
	b.Reset()
	if err := GenMarkdown(lone, &b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "SEE ALSO") {
		t.Errorf("a lone root has no SEE ALSO:\n%s", b.String())
	}
	_ = root
}
