package pflag

import (
	"net"
	"net/netip"
	"testing"
)

// This file sorts before the other test files on purpose: when a guard below is
// deleted, other tests reach the same nil access and crash the binary, and Go
// prints the failures of tests already finished before that crash. Running
// these first makes the assertion, not the panic, the first thing reported.

// noPanic reports, as an assertion, a panic raised by f. The guards below
// protect a nil or out-of-range access, so without them the code panics; a
// bare call would crash the whole binary instead of failing a test.
func noPanic(t *testing.T, what string, f func()) {
	t.Helper()
	recoverTo(t, what, f)
}

// TestNetGuardsAssertTheirBehaviour asserts the value on both sides of each
// guard that otherwise only a panic would reveal.
func TestNetGuardsAssertTheirBehaviour(t *testing.T) {
	for _, s := range []string{"::1", "2001:db8::1", "", "abc", "fffffff", "fffffff00"} {
		noPanic(t, "ParseIPv4Mask "+s, func() {
			if got := ParseIPv4Mask(s); got != nil {
				t.Errorf("ParseIPv4Mask(%q) = %v, want nil", s, got)
			}
		})
	}
	if got := ParseIPv4Mask("ffffff00"); got.String() != "ffffff00" {
		t.Errorf("ParseIPv4Mask(ffffff00) = %v", got)
	}
	if got := ParseIPv4Mask("::ffff:255.0.0.0"); got.String() != "ff000000" {
		t.Errorf("ParseIPv4Mask(v4-mapped) = %v", got)
	}

	fs := fuzzSet()
	fs.IPNet("ipn", net.IPNet{}, "")
	fs.IPNetSlice("ipnsl", nil, "")
	fs.Var(textOnly{"ipNet", "<nil>"}, "badn", "")
	fs.Var(textOnly{"ipNetSlice", "[x]"}, "badnsl", "")
	fs.Var(textOnly{"time", "2020-01-02"}, "faketime", "")

	noPanic(t, "Set ipNet", func() {
		if fs.Set("ipn", "nonsense") == nil {
			t.Errorf("Set ipNet accepted nonsense")
		}
		if fs.Set("ipn", "10.0.0.0/8") != nil {
			t.Errorf("Set ipNet refused a CIDR")
		}
	})
	noPanic(t, "GetIPNet", func() {
		if _, err := fs.GetIPNet("badn"); err == nil {
			t.Errorf("GetIPNet accepted unparsable text")
		}
	})
	noPanic(t, "Set ipNetSlice", func() {
		if fs.Set("ipnsl", "x") == nil {
			t.Errorf("Set ipNetSlice accepted nonsense")
		}
		if fs.Set("ipnsl", "10.0.0.0/8") != nil {
			t.Errorf("Set ipNetSlice refused a CIDR")
		}
	})
	noPanic(t, "GetIPNetSlice", func() {
		if _, err := fs.GetIPNetSlice("badnsl"); err == nil {
			t.Errorf("GetIPNetSlice accepted unparsable text")
		}
	})
	noPanic(t, "GetTime undefined", func() {
		if _, err := fs.GetTime("missing"); err == nil {
			t.Errorf("GetTime on an undefined flag returned no error")
		}
	})
	noPanic(t, "GetTime foreign Value", func() {
		if _, err := fs.GetTime("faketime"); err == nil {
			t.Errorf("GetTime on a foreign Value returned no error")
		}
	})
	noPanic(t, "GetText undefined", func() {
		if err := fs.GetText("missing", new(netip.Addr)); err == nil {
			t.Errorf("GetText on an undefined flag returned no error")
		}
	})
}
