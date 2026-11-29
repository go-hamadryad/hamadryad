// Package oracle holds the differential tests: the same inputs go through
// upstream spf13/pflag v1.1.0 and spf13/cobra v1.10.2 (downloaded by the go
// tool, never copied here) and through hamadryad, and the results are compared.
package oracle

import (
	"testing"

	"github.com/spf13/pflag"
)

func TestOracleErrorTexts(t *testing.T) {
	cases := map[string]string{
		"--zz":    "unknown flag: --zz",
		"-z":      "unknown shorthand flag: 'z' in -z",
		"--n":     "flag needs an argument: --n",
		"--n=abc": "invalid argument \"abc\" for \"--n\" flag: must be an integer",
		"---n":    "bad flag syntax: ---n",
	}
	for arg, want := range cases {
		fs := pflag.NewFlagSet("x", pflag.ContinueOnError)
		fs.SetOutput(discard{})
		fs.Int("n", 0, "")
		err := fs.Parse([]string{arg})
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %q", arg, err, want)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
