package pflag

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

// The fuzz tests of the parsers of net_values.go and misc_values.go. None has
// an oracle in this module (the differential tests of the oracle module hold
// the equality with upstream); each holds that the parser does not panic, and
// that what a successful Set stored is what the getter reads back from the
// printed text. The committed corpus is under testdata/fuzz.

func fuzzSet() *FlagSet {
	fs := NewFlagSet("fuzz", ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func FuzzIPSet(f *testing.F) {
	for _, s := range []string{"", "1.2.3.4", "::1", " 1.2.3.4 ", "<nil>", "fe80::1%eth0", "::ffff:1.2.3.4", "1.2.3", "\x00", "256.0.0.1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.IP("x", net.ParseIP("10.0.0.1"), "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetIP("x")
		if err != nil || got.String() != p.String() {
			t.Fatalf("Set(%q) stored %v, GetIP = %v, %v", s, *p, got, err)
		}
	})
}

func FuzzIPNetSet(f *testing.F) {
	for _, s := range []string{"", "10.0.0.0/8", "10.1.2.3/8", "::1/128", "2001:db8::/32", " 10.0.0.0/8 ", "1.2.3.4", "1.2.3.4/33", "/8", "\xff/8"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.IPNet("x", net.IPNet{}, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetIPNet("x")
		if err != nil || got.String() != p.String() {
			t.Fatalf("Set(%q) stored %v, GetIPNet = %v, %v", s, p, got, err)
		}
	})
}

func FuzzParseIPv4Mask(f *testing.F) {
	for _, s := range []string{"", "255.255.255.0", "ffffff00", "FFFFFF00", "::ffff:255.0.0.0", "::1", "_f_f_f_f", "-1-1-1-1", "0x0x0x0x", "zzzzzzzz", "ffffffff", "00000000"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		m := ParseIPv4Mask(s)
		if m == nil {
			return
		}
		if len(m) != 4 {
			t.Fatalf("ParseIPv4Mask(%q) = %v, not 4 bytes", s, m)
		}
		// the printed form is parsed back to the same mask
		if again := ParseIPv4Mask(m.String()); !bytes.Equal(again, m) {
			t.Fatalf("ParseIPv4Mask(%q) = %v, its text %q parses to %v", s, m, m.String(), again)
		}
		fs := fuzzSet()
		p := fs.IPMask("x", nil, "")
		if err := fs.Set("x", s); err != nil || !bytes.Equal(*p, m) {
			t.Fatalf("Set(%q) = %v, stored %v, want %v", s, err, *p, m)
		}
		if got, err := fs.GetIPv4Mask("x"); err != nil || !bytes.Equal(got, m) {
			t.Fatalf("GetIPv4Mask after %q = %v, %v", s, got, err)
		}
	})
}

func FuzzTimeSet(f *testing.F) {
	for _, s := range []string{"", "2020-01-02T03:04:05Z", "2020-01-02", "2020-01-02T03:04:05+01:00", " 2020-01-02 ", "2020-13-01", "0001-01-01", "2020-01-02T03:04:05.123456789Z", "\x00", "24:00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.Time("x", time.Time{}, []string{time.RFC3339, "2006-01-02", time.Kitchen}, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetTime("x")
		if err != nil || !got.Equal(*p) {
			t.Fatalf("Set(%q) stored %v, GetTime = %v, %v", s, *p, got, err)
		}
	})
}

func FuzzBytesHexSet(f *testing.F) {
	for _, s := range []string{"", "dead", "DEAD", "0", "zz", " dead ", "de ad", "0xdead", "\x00\xff", "abcdefABCDEF"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.BytesHex("x", nil, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetBytesHex("x")
		if err != nil || !bytes.Equal(got, *p) {
			t.Fatalf("Set(%q) stored %x, GetBytesHex = %x, %v", s, *p, got, err)
		}
	})
}

func FuzzBytesBase64Set(f *testing.F) {
	for _, s := range []string{"", "aGVsbG8=", "aGVsbG8", "a", "=", "YQ==", "_-8=", "+/8=", " aGVsbG8= ", "aGVs\nbG8=", "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.BytesBase64("x", nil, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetBytesBase64("x")
		if err != nil || !bytes.Equal(got, *p) {
			t.Fatalf("Set(%q) stored %x, GetBytesBase64 = %x, %v", s, *p, got, err)
		}
	})
}

func FuzzTextSet(f *testing.F) {
	for _, s := range []string{"", "1.2.3.4", "::1", "fe80::1%eth0", "x", "1.2.3.4%", "\x00", "::ffff:1.2.3.4"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		var a netip.Addr
		fs.TextVar(&a, "x", netip.MustParseAddr("1.2.3.4"), "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		var back netip.Addr
		if err := fs.GetText("x", &back); err != nil || back != a {
			t.Fatalf("Set(%q) stored %v, GetText = %v, %v", s, a, back, err)
		}
	})
}

// FuzzIPSliceSet also holds the claim setCSV relies on: once quote characters
// are removed, the CSV reader reports nothing but the end of input.
func FuzzIPSliceSet(f *testing.F) {
	for _, s := range []string{"", "1.2.3.4,::1", "1.2.3.4", `"1.2.3.4","::1"`, "1.2.3.4,,::1", "\n", "a\"b", "'", "\r\n", "1.2.3.4\n::1", " , ", "\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if _, err := readAsCSV(quoteRemover.Replace(s)); err != nil && err != io.EOF {
			t.Fatalf("readAsCSV(%q) = %v", s, err)
		}
		fs := fuzzSet()
		p := fs.IPSlice("x", nil, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetIPSlice("x")
		if err != nil || len(got) != len(*p) {
			t.Fatalf("Set(%q) stored %v, GetIPSlice = %v, %v", s, *p, got, err)
		}
		for i := range got {
			if !got[i].Equal((*p)[i]) {
				t.Fatalf("Set(%q) stored %v, GetIPSlice = %v", s, *p, got)
			}
		}
	})
}

func FuzzIPNetSliceSet(f *testing.F) {
	for _, s := range []string{"", "10.0.0.0/8,2001:db8::/32", "10.0.0.0/8", `"10.0.0.0/8"`, "10.0.0.0/8,,10.0.0.0/9", "\n", "a\"b", "10.0.0.0/8\n::1/128", " , ", "\xff/8"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		fs := fuzzSet()
		p := fs.IPNetSlice("x", nil, "")
		if err := fs.Set("x", s); err != nil {
			return
		}
		got, err := fs.GetIPNetSlice("x")
		if err != nil || len(got) != len(*p) {
			t.Fatalf("Set(%q) stored %v, GetIPNetSlice = %v, %v", s, *p, got, err)
		}
		for i := range got {
			if got[i].String() != (*p)[i].String() {
				t.Fatalf("Set(%q) stored %v, GetIPNetSlice = %v", s, *p, got)
			}
		}
	})
}
