package shellwords

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"os/exec"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"
)

type splitCase struct {
	name string
	in   string
	want []string
	// sh: the input is safe to feed to /bin/sh (no expansion, no unquoted
	// newline, no refused construct), so the differential test runs it.
	sh bool
}

var splitCases = []splitCase{
	{"empty", ``, []string{}, true},
	{"blank only", " \t ", []string{}, true},
	{"2.3 separators", "a b\tc", []string{"a", "b", "c"}, true},
	{"2.3 CR FF VT are literal bytes", "a\rb a\fb a\vb", []string{"a\rb", "a\fb", "a\vb"}, true},
	{"2.3 rule 8 hash after empty quotes", `''#x`, []string{"#x"}, true},
	{"2.3 rule 8 hash after double quotes", `"x"#`, []string{"x#"}, true},
	{"2.3 rule 8 hash after continuation", "a\\\n#b", []string{"a#b"}, true},
	{"2.2.3 plain dollar stays literal", `"a$" "$ b" "$$"`, []string{"a$", "$ b", "$$"}, false}, // sh expands $$
	{"2.2 plain dollar unquoted", `a$ $ $$`, []string{"a$", "$", "$$"}, false},
	{"2.2.1 continuation after dollar", "$\\\nx", []string{"$x"}, false}, // sh expands $x
	{"2.2.1 continuation after dollar at end", "a $\\\n", []string{"a", "$"}, true},
	{"2.2.3 continuation after dollar before close", "\"$\\\n\"", []string{"$"}, true},
	{"2.2.3 dollar before close quote", `"a$"b`, []string{"a$b"}, true},
	{"2.2 dollar at end of input", `a $`, []string{"a", "$"}, true},
	{"2.2 dollar at end of double quote", `"$"`, []string{"$"}, true},
	{"2.2.3 plain dollar before space", `"a$" "$ b"`, []string{"a$", "$ b"}, true},
	{"2.2.1 escaped dollar before quote", `\$'a b'`, []string{"$a b"}, true},
	{"2.2.3 escaped dollar brace", `"\${x} \$(y)"`, []string{"${x} $(y)"}, true},
	{"2.2.3 escaped backquote", "\"\\`x\\`\"", []string{"`x`"}, true},
	{"2.2.2 expansion openers in single quotes", "'$'\"'\" '${' '$(' '`'", []string{"$'", "${", "$(", "`"}, true},
	{"quoted path with parentheses", `ls '/Program Files (x86)'`, []string{"ls", "/Program Files (x86)"}, true},
	{"2.3 runs of separators", "  a \t  b  ", []string{"a", "b"}, true},
	{"2.2.2 single quotes literal", `'a b\c"d$e'`, []string{`a b\c"d$e`}, true},
	{"2.2.2 empty single quotes", `''`, []string{""}, true},
	{"2.2.3 empty double quotes", `"" a`, []string{"", "a"}, true},
	{"2.2.3 double quotes keep space", `"a  b"`, []string{"a  b"}, true},
	{"2.2.3 backslash dollar", `"\$x"`, []string{"$x"}, true},
	{"2.2.3 backslash backtick", "\"\\`x\"", []string{"`x"}, true},
	{"2.2.3 backslash quote", `"a\"b"`, []string{`a"b`}, true},
	{"2.2.3 backslash backslash", `"a\\b"`, []string{`a\b`}, true},
	{"2.2.3 backslash newline removed", "\"a\\\nb\"", []string{"ab"}, true},
	{"2.2.3 other backslash literal", `"a\nb\ c"`, []string{`a\nb\ c`}, true},
	{"2.2.3 newline literal", "\"a\nb\"", []string{"a\nb"}, true},
	{"2.2.1 backslash space", `a\ b`, []string{"a b"}, true},
	{"2.2.1 backslash quote", `\' \"`, []string{"'", `"`}, true},
	{"2.2.1 backslash backslash", `a\\b`, []string{`a\b`}, true},
	{"2.2.1 backslash newline removed", "a\\\nb", []string{"ab"}, true},
	{"2.2.1 backslash newline alone", " \\\n x", []string{"x"}, true},
	{"2.2.1 backslash dollar", `\$HOME`, []string{"$HOME"}, true},
	{"2.2 adjacent parts join", `a"b c"'d'`, []string{"ab cd"}, true},
	{"2.2 quote then unquoted", `'a'b"c"`, []string{"abc"}, true},
	{"2.2 empty part keeps word", `a''b ''c`, []string{"ab", "c"}, true},
	{"2.2.3 single quote inside double", `"it's"`, []string{"it's"}, true},
	{"2.2.2 double quote inside single", `'say "hi"'`, []string{`say "hi"`}, true},
	{"diskimage exclude", `--exclude "Library/Application Support"`, []string{"--exclude", "Library/Application Support"}, true},
	{"no expansion var", `'$VAR' '${x}' '$(x)'`, []string{"$VAR", "${x}", "$(x)"}, true},
	{"no expansion unquoted var", `$VAR $x`, []string{"$VAR", "$x"}, false},
	{"no expansion glob", `*.go ?x [a]`, []string{"*.go", "?x", "[a]"}, false},
	{"no expansion tilde", `~ ~/x`, []string{"~", "~/x"}, false},
	{"2.3 hash inside a word", `a#b x#`, []string{"a#b", "x#"}, true},
	{"2.3 hash quoted", `'#a' "#b" \#c`, []string{"#a", "#b", "#c"}, true},
	{"operators quoted", `'|' "&" \; '<' ">" "(" \)`, []string{"|", "&", ";", "<", ">", "(", ")"}, true},
	{"non UTF-8 passes", "\xff\xfe '\xc3'", []string{"\xff\xfe", "\xc3"}, true},
	{"carriage return literal", "a\rb", []string{"a\rb"}, true},
}

func TestSplit(t *testing.T) {
	for _, c := range splitCases {
		got, err := safeSplit(t, c.name, c.in)
		if err != nil {
			t.Errorf("%s: Split(%q) error %v", c.name, c.in, err)
			continue
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: Split(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestRefusals(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		offset int
	}{
		{"2.3 operator |", `a | b`, 2},
		{"2.3 operator &", `a&b`, 1},
		{"2.3 operator ;", `a;`, 1},
		{"2.3 operator <", `< a`, 0},
		{"2.3 operator >", `a >b`, 2},
		{"2.3 operator (", `a (`, 2},
		{"2.3 operator )", `a)`, 1},
		{"2.3 rule 9 comment at start", `# x`, 0},
		{"2.3 rule 9 comment after word", `a #b`, 2},
		{"2.3 rule 9 comment after continuation", "a \\\n#b", 4},
		{"2.2.2 unterminated single", `a 'b c`, 2},
		{"2.2.3 unterminated double", `a "b c`, 2},
		{"2.2.3 double ends in backslash", `"a\`, 0},
		{"2.2.3 escaped quote does not close", `"a\"`, 0},
		{"2.2.1 trailing backslash", `ab \`, 3},
		{"2.3 unquoted newline", "a\nrm x", 1},
		{"2.3 unquoted newline after continuation", "a\\\n\nb", 3},
		{"2.2.4 dollar-single-quote", `$'a\nb'`, 0},
		{"2.2.4 dollar-single-quote mid-word", `a$'x'`, 1},
		{"2.2.4 dollar-single-quote in double quotes", `"$'x'"`, 1},
		{"2.3 rule 5 dollar brace", `${x}`, 0},
		{"2.3 rule 5 dollar brace in double quotes", `"${x:-"a b"}"`, 1},
		{"2.3 rule 5 dollar paren", `$(x)`, 0},
		{"2.3 rule 5 dollar paren in double quotes", `"a$(x)"`, 2},
		{"2.2.1 continuation: dollar paren in double quotes", "\"$\\\n(echo PWNED)\"", 1},
		{"2.2.1 continuation: dollar brace unquoted", "a $\\\n{x} b", 2},
		{"2.2.1 continuation: dollar brace in double quotes", "\"$\\\n{x:-\"a b\"}\"", 1},
		{"2.2.1 continuation: dollar single quote", "$\\\n'a b'", 0},
		{"2.2.1 continuation: two pairs unquoted", "$\\\n\\\n(", 0},
		{"2.2.1 continuation: two pairs in double quotes", "\"$\\\n\\\n(x)\"", 1},
		{"2.2.1 continuation: dollar double quote", "$\\\n\"a\"", 0},
		{"2.2.4 dollar double quote", `$"a b"`, 0},
		{"2.2.4 dollar double quote mid-word", `a$"x"`, 1},
		{"2.2.1 continuation before hash", "a \\\n#x", 4},
		{"2.2.1 continuation before operator", "a \\\n|", 4},
		{"2.2.1 continuation after dollar before operator", "$\\\n|", 3},
		{"2.3 rule 5 backquote", "a`b c`", 1},
		{"2.3 rule 5 backquote in double quotes", "\"a`b`\"", 2},
		{"migration: parentheses in a path", `ls /Program Files (x86)`, 18},
		{"migration: hash word", `cat #x`, 4},
		{"2.3 rule 9 comment after quoted continuation", " \\\n#b", 3},
		{"NUL alone in single quotes", "'\x00'", 1},
		{"NUL unquoted", "a\x00", 1},
		{"NUL after backslash", "\\\x00", 1},
		{"NUL in single quotes", "'a\x00'", 2},
		{"NUL in double quotes", "\"a\x00\"", 2},
	}
	for _, c := range cases {
		got, err := safeSplit(t, c.name, c.in)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: Split(%q) = %q, %v; want *SyntaxError", c.name, c.in, got, err)
			continue
		}
		if se.Offset != c.offset {
			t.Errorf("%s: offset %d, want %d (%v)", c.name, se.Offset, c.offset, err)
		}
		if got != nil {
			t.Errorf("%s: words returned with an error: %q", c.name, got)
		}
		if se.Error() == "" {
			t.Errorf("%s: empty message", c.name)
		}
	}
}

// safeSplit turns a panic into a test failure, so that a refusal removed
// from Split fails an assertion instead of crashing the whole run.
func safeSplit(t *testing.T, name, in string) (words []string, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: Split(%q) panicked: %v", name, in, r)
			err = nil
		}
	}()
	return Split(in)
}

func TestMaxInput(t *testing.T) {
	if _, err := safeSplit(t, "max", strings.Repeat("a", MaxInput)); err != nil {
		t.Errorf("MaxInput bytes: %v", err)
	}
	_, err := safeSplit(t, "max+1", strings.Repeat("a", MaxInput+1))
	if !errors.Is(err, ErrTooLong) {
		t.Errorf("MaxInput+1 bytes: err = %v, want ErrTooLong", err)
	}
	// The refusal precedes any work: an over-long input that would also be
	// a syntax error reports the length.
	_, err = Split(strings.Repeat("|", MaxInput+1))
	if !errors.Is(err, ErrTooLong) {
		t.Errorf("long operator input: err = %v, want ErrTooLong", err)
	}
}

// minBatch is how long a timed batch of Split calls lasts at least, at each
// size: long enough that a scheduler pause or one garbage collection is a
// small part of it.
const minBatch = 10 * time.Millisecond

// maxBatchAlloc bounds what one batch allocates: the collector is off while
// timing, so a batch's garbage stays until the runtime.GC before the next.
const maxBatchAlloc = 256 << 20

// batch times reps calls of Split on in and returns the time per call. The
// collection that clears the garbage of the batches so far runs before the
// timer, for the large input only: the small batches are cheap to leave.
func batch(t *testing.T, name, in string, reps int, gc bool) time.Duration {
	t.Helper()
	if gc {
		runtime.GC()
	}
	start := time.Now()
	for r := 0; r < reps; r++ {
		if _, err := safeSplit(t, name, in); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return time.Since(start) / time.Duration(reps)
}

// calibrate returns the number of calls that makes a batch last minBatch,
// lowered so that the batch allocates at most maxBatchAlloc.
func calibrate(t *testing.T, name, in string) int {
	t.Helper()
	reps := 1
	for {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		for r := 0; r < reps; r++ {
			if _, err := safeSplit(t, name, in); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		if elapsed >= minBatch {
			if perCall := int((after.TotalAlloc - before.TotalAlloc) / uint64(reps)); perCall > 0 {
				reps = max(1, min(reps, maxBatchAlloc/perCall))
			}
			return reps
		}
		reps *= 2
	}
}

// TestLinear asserts that Split is linear in the input length, by a growth
// ratio rather than a wall-clock bound, so it measures the algorithm and not
// the load of the host. Each shape is built at MaxInput/128 and at MaxInput,
// a size factor f = 128. A linear Split takes about f times as long on the
// larger input, a quadratic one about f^2 = 16384 times. The bound, 535, is
// the geometric mean of the largest linear ratio measured (220.4 in 30 runs)
// and the smallest ratio of a quadratic injection (1300.5: a strings.Contains
// of the prefix every 256 bytes, in the main loop and in the double-quote
// loop, 3 runs each). The quotients are 2.43 on each side. They were measured
// at a 1-minute load of 50 to 110, a worst case CI does not see; a quiet host
// has smaller noise. A growth well below n^1.4 is not caught.
// Small and large batches alternate, so a burst of load hits both sizes
// alike, and each size keeps its fastest batch: load only ever adds time.
// Race instrumentation is not a property of the algorithm and adds noise of
// its own, so the test does not run under it. The collector is off while the
// test runs, and runs before each large batch instead: Split allocates, and a
// collection during the large input costs more than during the small one (a
// larger live heap), which would inflate the ratio. Each batch allocates at
// most maxBatchAlloc (256 MiB), so memory stays bounded. Each size is
// calibrated once per shape.
func TestLinear(t *testing.T) {
	if raceEnabled {
		t.Skip("timing ratios are not meaningful under the race detector")
	}
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	const (
		factor = 128
		small  = MaxInput / factor
		large  = MaxInput
		bound  = 535.0 // geometric mean of the measured linear maximum and quadratic minimum
		k      = 9
	)
	shapes := []struct {
		name  string
		build func(size int) string
	}{
		{"one long word", func(n int) string { return strings.Repeat("a", n) }},
		{"a space a ...", func(n int) string { return strings.Repeat("a ", n/2) }},
		{"quoted words", func(n int) string { return strings.Repeat(`"a" `, n/4) }},
		{"escapes", func(n int) string { return strings.Repeat(`\a`, n/2) }},
		{"one long quote", func(n int) string { return `"` + strings.Repeat("a", n-2) + `"` }},
	}
	for _, s := range shapes {
		in, big := s.build(small), s.build(large)
		rs, rl := calibrate(t, s.name, in), calibrate(t, s.name, big)
		ts, tl := time.Duration(1<<63-1), time.Duration(1<<63-1)
		for i := 0; i < k; i++ {
			ts = min(ts, batch(t, s.name, in, rs, false))
			tl = min(tl, batch(t, s.name, big, rl, true))
		}
		ratio := float64(tl) / float64(ts)
		t.Logf("%s: n=%v %dn=%v ratio %.1f", s.name, ts, factor, tl, ratio)
		if ratio > bound {
			t.Errorf("%s: time grew %.1fx for %dx the input (%v -> %v), want under %.0fx (linear is about %d)", s.name, ratio, factor, ts, tl, bound, factor)
		}
	}
}

// safeJoin is safeSplit for Join.
func safeJoin(t *testing.T, w []string) (s string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Join(%q) panicked: %v", w, r)
		}
	}()
	return Join(w)
}

func TestJoin(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{""}, "''"},
		{[]string{"a", ""}, "a ''"},
		{[]string{"--verbose", "a=b", "/usr/bin/x-1.2_3@h%p+q:r,s"}, "--verbose 'a=b' /usr/bin/x-1.2_3@h%p+q:r,s"},
		{[]string{"a b"}, "'a b'"},
		{[]string{"a'b"}, `'a'\''b'`},
		{[]string{"'"}, `''\'''`},
		{[]string{"$x", "*", "~", "#", "|", "\n", "é", "a;b", "(", "`"}, "'$x' '*' '~' '#' '|' '\n' 'é' 'a;b' '(' '`'"},
	} {
		if got := safeJoin(t, c.in); got != c.want {
			t.Errorf("Join(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJoinSplit(t *testing.T) {
	for _, w := range [][]string{
		nil, {""}, {"a"}, {"it's"}, {"'"}, {"''"}, {"a b", "", "$x", "`y`", "\\", "\n", "*", "#", "|", "\xff"},
		{"--verbose", "a=b", "$'x'", "${x}", "$(x)", "\"", "\r\f\v"},
	} {
		got, err := safeSplit(t, "joinsplit", safeJoin(t, w))
		if err != nil || !slices.Equal(got, w) {
			t.Errorf("Split(Join(%q)) = %q, %v", w, got, err)
		}
	}
}

func FuzzSplit(f *testing.F) {
	for _, c := range splitCases {
		f.Add(c.in)
	}
	f.Add("a | b")
	f.Add(`"a\`)
	f.Add("'a")
	f.Fuzz(func(t *testing.T, s string) {
		words, err := safeSplit(t, "fuzz", s)
		if err != nil {
			var se *SyntaxError
			if errors.As(err, &se) && (se.Offset < 0 || se.Offset >= len(s)) {
				t.Fatalf("offset %d outside input of %d bytes: %q", se.Offset, len(s), s)
			}
			return
		}
		again, err := safeSplit(t, "fuzz round trip", safeJoin(t, words))
		if err != nil || !slices.Equal(again, words) {
			t.Fatalf("round trip of %q gives %q, %v", words, again, err)
		}
	})
}

// TestDifferentialSh compares Split with /bin/sh on the table and on
// generated inputs that contain no expansion character, no operator and no
// unquoted newline.
func TestDifferentialSh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh on Windows")
	}
	sh, err := exec.LookPath("/bin/sh")
	if err != nil {
		t.Skip("no /bin/sh")
	}
	check := func(in string) {
		want, err := Split(in)
		if err != nil {
			return // refused: sh is not compared
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// A leading X keeps zero words distinguishable from one empty word.
		cmd := exec.CommandContext(ctx, sh, "-c", `printf "%s\0" X `+in)
		cmd.Env = []string{}
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("sh refused %q which Split accepts: %v", in, err)
			return
		}
		got := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		if len(got) == 0 || got[0] != "X" {
			t.Errorf("sh output for %q unreadable: %q", in, out)
			return
		}
		if !slices.Equal(got[1:], want) {
			t.Errorf("input %q: sh gives %q, Split gives %q", in, got[1:], want)
		}
	}
	for _, c := range splitCases {
		if c.sh && !bytes.Contains([]byte(c.in), []byte{0}) {
			check(c.in)
		}
	}
	pieces := []string{"a", "b", "-x", "=", " ", " ", "\t", "'", "'", `"`, `"`, `\`, `\ `, `\"`, `\\`, `\'`, "'q r'", `"s t"`, `""`, `''`, "#", "é", "\xff", "\r", "$ ", `"$"`, "\\\n"}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		var sb strings.Builder
		for range 1 + rng.IntN(10) {
			sb.WriteString(pieces[rng.IntN(len(pieces))])
		}
		in := sb.String()
		check(in)
		// Continuation mode: backslash-newline pairs inserted at random
		// byte offsets (XCU 2.2.1: sh removes them before tokenising).
		for range 1 + rng.IntN(3) {
			k := rng.IntN(len(in) + 1)
			in = in[:k] + "\\\n" + in[k:]
		}
		check(in)
	}
	// Refused inputs must stay refused with a continuation after the $.
	for _, in := range []string{"\"$\\\n(echo PWNED)\"", "a $\\\n{x} b", "$\\\n'a b'", "$\\\n\\\n("} {
		if _, err := Split(in); err == nil {
			t.Errorf("Split(%q) accepted", in)
		}
	}
}
