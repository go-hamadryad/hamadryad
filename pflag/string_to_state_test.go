package pflag

import "testing"

// impostor reports the type name of a stringToString flag without being one.
type impostor struct{}

func (impostor) String() string   { return "" }
func (impostor) Set(string) error { return nil }
func (impostor) Type() string     { return "stringToString" }

func TestGetStringToStringRefusesAnImpostor(t *testing.T) {
	fs := NewFlagSet("x", ContinueOnError)
	fs.Var(impostor{}, "imp", "u")
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for a foreign Value claiming the stringToString type")
		}
	}()
	_, _ = fs.GetStringToString("imp")
}
