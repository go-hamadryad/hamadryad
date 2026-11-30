package pflag

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

// csvOracle is what encoding/csv writes for one record.
func csvOracle(t *testing.T, vals []string) string {
	t.Helper()
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write(vals); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}

// TestWriteAsCSVMatchesEncodingCSV compares every record of up to three
// fields, each up to four characters over an alphabet that holds every
// character the quoting rules look at.
func TestWriteAsCSVMatchesEncodingCSV(t *testing.T) {
	alphabet := []string{"a", " ", ",", `"`, "\n", "\r", `\`, ".", "é", "\t", " "}
	fields := []string{""}
	level := []string{""}
	for n := 0; n < 4; n++ {
		var next []string
		for _, p := range level {
			for _, c := range alphabet {
				next = append(next, p+c)
			}
		}
		fields = append(fields, next...)
		level = next
	}
	fields = append(fields, `\.`, `x\.`, `\.x`)
	for _, a := range fields {
		for _, rec := range [][]string{{a}, {"p", a}, {a, "q"}, {a, a, "r"}} {
			if got, want := writeAsCSV(rec), csvOracle(t, rec); got != want {
				t.Fatalf("writeAsCSV(%q) = %q, encoding/csv says %q", rec, got, want)
			}
		}
	}
	for _, rec := range [][]string{nil, {}, {""}, {"", ""}, {"", "", ""}} {
		if got, want := writeAsCSV(rec), csvOracle(t, rec); got != want {
			t.Errorf("writeAsCSV(%q) = %q, encoding/csv says %q", rec, got, want)
		}
	}
}

// The map and slice printers write straight into one buffer; they must still
// print what encoding/csv writes for the same record.
func TestPrintersMatchEncodingCSV(t *testing.T) {
	keys := []string{"", "k", " k", "\tk", "a,b", `a"b`, "a\nb", `\.`, "é"}
	vals := []string{"", "v", " v", "a,b", `a"b`, "a\rb", `\.`}
	for _, k := range keys {
		for _, v := range vals {
			m := map[string]string{k: v}
			var sv stringToStringValue
			sv.value = &m
			if got, want := sv.String(), "["+csvOracle(t, []string{k + "=" + v})+"]"; got != want {
				t.Errorf("stringToString{%q:%q} = %q, encoding/csv says %q", k, v, got, want)
			}
		}
	}
	for _, a := range keys {
		for _, b := range vals {
			l := []string{a, b, a}
			sv := stringSliceValue{value: &l}
			if got, want := sv.String(), "["+csvOracle(t, l)+"]"; got != want {
				t.Errorf("stringSlice%q = %q, encoding/csv says %q", l, got, want)
			}
		}
	}
}
