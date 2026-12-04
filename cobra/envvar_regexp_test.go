package cobra

import (
	"regexp"
	"testing"
)

// upstreamSubst is spf13/cobra v1.10.2's configEnvVar substitution, verbatim:
// the oracle substNonEnvChars must equal for every input (regexp is allowed in
// tests; the non-test dependency graph is guarded by TestNoRegexpInCobraDeps in deps_test.go).
var upstreamSubst = regexp.MustCompile(`[^A-Z0-9_]`)

func checkSubst(t *testing.T, s string) {
	t.Helper()
	if got, want := substNonEnvChars(s), upstreamSubst.ReplaceAllString(s, "_"); got != want {
		t.Errorf("substNonEnvChars(%q) = %q, regexp gives %q", s, got, want)
	}
}

func TestSubstNonEnvCharsMatchesRegexp(t *testing.T) {
	for _, s := range []string{
		"", "A", "ABC_DEF_0123456789", "my-prog_COMPLETION_DESCRIPTIONS",
		"a", "z", "@", "[", "`", "{", "/", ":", "-", " ", "\x00", "\x7f",
		// The byte on each side of every range: '/' '0' '9' ':', '@' 'A' 'Z' '['.
		"Z", "^", "A", "0", "9", "_",
		// Runes whose low byte is in range (U+0141 -> 'A', U+0130 -> '0'): a
		// byte truncation would keep them.
		"Ł", "İ", "Ś", "ĀŁ",
		"é", "日本語", "\U0001F600", "AéB", "�", "A�B",
		"\xff", "\xc3", "\xc3\x28", "\xe2\x82", "\xf0\x9f\x98", "\xed\xa0\x80",
		"\xc0\x80", "A\xffB\xfeC", "\xe2\x82\xe2\x82\xac",
	} {
		checkSubst(t, s)
	}
	// The wiring: configEnvVar upper-cases then substitutes.
	if got, want := configEnvVar("my-prog.é\xff", "COMPLETION_DESCRIPTIONS"), "MY_PROG____COMPLETION_DESCRIPTIONS"; got != want { // "." "É" "�" then the separator "_"
		t.Errorf("configEnvVar = %q, want %q", got, want)
	}
}

// TestSubstNonEnvCharsAllocations holds the fast path: a name that needs no
// substitution is returned as is, with no allocation; one that does costs the
// builder's single allocation.
func TestSubstNonEnvCharsAllocations(t *testing.T) {
	clean, dirty := "MY_PROG_COMPLETION_DESCRIPTIONS", "MY-PROG_COMPLETION_DESCRIPTIONS"
	var sink string
	if n := testing.AllocsPerRun(100, func() { sink = substNonEnvChars(clean) }); n != 0 {
		t.Errorf("clean name: %v allocations, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() { sink = substNonEnvChars(dirty) }); n != 1 {
		t.Errorf("name to substitute: %v allocations, want 1", n)
	}
	_ = sink
}

func FuzzSubstNonEnvChars(f *testing.F) {
	for _, s := range []string{
		"", "ABC_09", "my-prog", "é", "日本語", "\xff", "\xc3\x28", "\xe2\x82", "A�B",
		"Z", "^", "@", "[", "/", ":", "`", "AZ09_", "@A", "Z[", "/0", "9:",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { checkSubst(t, s) })
}
