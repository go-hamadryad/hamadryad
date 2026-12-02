package pflag

import (
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// textOnly is a Value that claims a Type and prints a fixed text, to reach the
// getters' re-parse errors, which no Value of this package can produce.
type textOnly struct{ typ, text string }

func (v textOnly) String() string   { return v.text }
func (v textOnly) Set(string) error { return nil }
func (v textOnly) Type() string     { return v.typ }

func netTestSet() *FlagSet {
	fs := fuzzSet()
	fs.Var(textOnly{"int", "1"}, "other", "")
	return fs
}

func eqErr(t *testing.T, what string, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Errorf("%s: error %v, want %q", what, err, want)
	}
}

func TestNetGettersRefuseWrongAndMissing(t *testing.T) {
	fs := netTestSet()
	for _, name := range []string{"nope", "other"} {
		missing := name == "nope"
		msg := func(typ string) string {
			if missing {
				// GetTime and GetText word it as upstream does, apart from NotExistError
				if typ == "time" || typ == "*netip.Addr" {
					return "flag accessed but not defined: nope"
				}
				return `flag "nope" does not exist`
			}
			return "trying to get " + typ + " value of flag of type int"
		}
		_, err := fs.GetIP(name)
		eqErr(t, "GetIP "+name, err, msg("ip"))
		sl, err := fs.GetIPSlice(name)
		eqErr(t, "GetIPSlice "+name, err, msg("ipSlice"))
		if sl == nil || len(sl) != 0 {
			t.Errorf("GetIPSlice %s: %#v, want an empty non-nil slice", name, sl)
		}
		_, err = fs.GetIPv4Mask(name)
		eqErr(t, "GetIPv4Mask "+name, err, msg("ipMask"))
		_, err = fs.GetIPNet(name)
		eqErr(t, "GetIPNet "+name, err, msg("ipNet"))
		nsl, err := fs.GetIPNetSlice(name)
		eqErr(t, "GetIPNetSlice "+name, err, msg("ipNetSlice"))
		if nsl == nil || len(nsl) != 0 {
			t.Errorf("GetIPNetSlice %s: %#v, want an empty non-nil slice", name, nsl)
		}
		b, err := fs.GetBytesHex(name)
		eqErr(t, "GetBytesHex "+name, err, msg("bytesHex"))
		if b == nil || len(b) != 0 {
			t.Errorf("GetBytesHex %s: %#v, want an empty non-nil slice", name, b)
		}
		b, err = fs.GetBytesBase64(name)
		eqErr(t, "GetBytesBase64 "+name, err, msg("bytesBase64"))
		if b == nil || len(b) != 0 {
			t.Errorf("GetBytesBase64 %s: %#v, want an empty non-nil slice", name, b)
		}
		tm, err := fs.GetTime(name)
		eqErr(t, "GetTime "+name, err, msg("time"))
		if !tm.IsZero() {
			t.Errorf("GetTime %s: %v", name, tm)
		}
		err = fs.GetText(name, new(netip.Addr))
		eqErr(t, "GetText "+name, err, msg("*netip.Addr"))
	}
}

func TestNetGettersRefuseUnparsableText(t *testing.T) {
	fs := fuzzSet()
	fs.Var(textOnly{"ip", "?010203"}, "ip", "")
	fs.Var(textOnly{"ipMask", "010203"}, "mask", "")
	fs.Var(textOnly{"ipNet", "<nil>"}, "ipn", "")
	fs.Var(textOnly{"ipSlice", "[1.2.3.4,x]"}, "ipsl", "")
	fs.Var(textOnly{"ipNetSlice", "[10.0.0.0/8,x]"}, "ipnsl", "")
	fs.Var(textOnly{"bytesHex", "zz"}, "bh", "")
	fs.Var(textOnly{"bytesBase64", "a"}, "bb", "")
	fs.Var(textOnly{"time", "zz"}, "tm", "")
	fs.Var(textOnly{"*netip.Addr", "x"}, "txt", "")

	_, err := fs.GetIP("ip")
	eqErr(t, "GetIP", err, "invalid string being converted to IP address: ?010203")
	_, err = fs.GetIPv4Mask("mask")
	eqErr(t, "GetIPv4Mask", err, "unable to parse 010203 as net.IPMask")
	_, err = fs.GetIPNet("ipn")
	eqErr(t, "GetIPNet", err, "invalid string being converted to IPNet: <nil>")
	sl, err := fs.GetIPSlice("ipsl")
	eqErr(t, "GetIPSlice", err, "invalid string being converted to IP address: x")
	if sl == nil || len(sl) != 0 {
		t.Errorf("GetIPSlice: %#v", sl)
	}
	nsl, err := fs.GetIPNetSlice("ipnsl")
	eqErr(t, "GetIPNetSlice", err, "invalid string being converted to CIDR: x")
	if nsl == nil || len(nsl) != 0 {
		t.Errorf("GetIPNetSlice: %#v", nsl)
	}
	b, err := fs.GetBytesHex("bh")
	eqErr(t, "GetBytesHex", err, "invalid string being converted to Bytes: zz encoding/hex: invalid byte: U+007A 'z'")
	if b == nil || len(b) != 0 {
		t.Errorf("GetBytesHex: %#v", b)
	}
	b, err = fs.GetBytesBase64("bb")
	eqErr(t, "GetBytesBase64", err, "invalid string being converted to Bytes: a illegal base64 data at input byte 0")
	if b == nil || len(b) != 0 {
		t.Errorf("GetBytesBase64: %#v", b)
	}
	_, err = fs.GetTime("tm")
	eqErr(t, "GetTime", err, "value zz is not a time")
	eqErr(t, "GetText", fs.GetText("txt", new(netip.Addr)), `ParseAddr("x"): unable to parse IP`)
}

func TestNetSetErrors(t *testing.T) {
	fs := fuzzSet()
	fs.IP("ip", net.ParseIP("1.1.1.1"), "")
	fs.IPMask("mask", net.CIDRMask(8, 32), "")
	fs.IPNet("ipn", net.IPNet{}, "")
	fs.IPSlice("ipsl", nil, "")
	fs.IPNetSlice("ipnsl", nil, "")
	fs.BytesHex("bh", nil, "")
	fs.BytesBase64("bb", nil, "")
	fs.Time("tm", time.Time{}, []string{"2006-01-02", time.Kitchen}, "")
	fs.TextVar(new(netip.Addr), "txt", netip.Addr{}, "")

	eqErr(t, "ip", fs.Set("ip", "x y"), `invalid argument "x y" for "--ip" flag: failed to parse IP: "x y"`)
	eqErr(t, "mask", fs.Set("mask", "1.2"), `invalid argument "1.2" for "--mask" flag: failed to parse IP mask: "1.2"`)
	if err := fs.Set("ipn", "1.2.3.4"); err == nil || !strings.Contains(err.Error(), "invalid CIDR address: 1.2.3.4") {
		t.Errorf("ipn: %v", err)
	}
	eqErr(t, "ipsl", fs.Set("ipsl", "1.2.3.4,x"), `invalid argument "1.2.3.4,x" for "--ipsl" flag: invalid string being converted to IP address: x`)
	eqErr(t, "ipnsl", fs.Set("ipnsl", "10.0.0.0/8,x"), `invalid argument "10.0.0.0/8,x" for "--ipnsl" flag: invalid string being converted to CIDR: x`)
	if err := fs.Set("bh", "zz"); err == nil || !strings.Contains(err.Error(), "invalid byte") {
		t.Errorf("bh: %v", err)
	}
	if err := fs.Set("bb", "a"); err == nil || !strings.Contains(err.Error(), "illegal base64") {
		t.Errorf("bb: %v", err)
	}
	eqErr(t, "tm", fs.Set("tm", " x "),
		"invalid argument \" x \" for \"--tm\" flag: invalid time format `x` must be one of: `2006-01-02`, `3:04PM`")

	if err := fs.Set("txt", "x"); err == nil {
		t.Errorf("txt: no error")
	}
}

func TestNetValuesRoundTrip(t *testing.T) {
	fs := fuzzSet()
	ip := fs.IP("ip", nil, "")
	ipsl := fs.IPSlice("ipsl", nil, "")
	mask := fs.IPMask("mask", nil, "")
	ipn := fs.IPNet("ipn", net.IPNet{}, "")
	ipnsl := fs.IPNetSlice("ipnsl", nil, "")
	bh := fs.BytesHex("bh", nil, "")
	bb := fs.BytesBase64("bb", nil, "")
	tm := fs.Time("tm", time.Time{}, []string{"2006-01-02"}, "")
	var txt netip.Addr
	fs.TextVar(&txt, "txt", netip.Addr{}, "")
	err := fs.Parse([]string{"--ip= 1.2.3.4 ", "--ipsl=1.2.3.4", "--ipsl", `"::1", 2.2.2.2`, "--mask=ffffff00", "--ipn=10.1.2.3/8",
		"--ipnsl=10.0.0.0/8", "--ipnsl=2001:db8::/32", "--bh=DEAD", "--bb=aGVsbG8=", "--tm=2020-01-02", "--txt=::1"})
	if err != nil {
		t.Fatal(err)
	}
	if ip.String() != "1.2.3.4" || len(*ipsl) != 3 || mask.String() != "ffffff00" || ipn.String() != "10.0.0.0/8" ||
		len(*ipnsl) != 2 || string(*bh) != "\xde\xad" || string(*bb) != "hello" || tm.Format("2006-01-02") != "2020-01-02" || txt.String() != "::1" {
		t.Fatalf("parse: %v %v %v %v %v %x %q %v %v", ip, *ipsl, mask, ipn, *ipnsl, *bh, *bb, tm, txt)
	}
	for name, want := range map[string]string{"ip": "1.2.3.4", "ipsl": "[1.2.3.4,::1,2.2.2.2]", "mask": "ffffff00", "ipn": "10.0.0.0/8",
		"ipnsl": "[10.0.0.0/8,2001:db8::/32]", "bh": "DEAD", "bb": "aGVsbG8=", "tm": "2020-01-02T00:00:00Z", "txt": "::1"} {
		if got := fs.Lookup(name).Value.String(); got != want {
			t.Errorf("%s prints %q, want %q", name, got, want)
		}
	}
	if got, err := fs.GetIP("ip"); err != nil || got.String() != "1.2.3.4" {
		t.Errorf("GetIP = %v, %v", got, err)
	}
	if got, err := fs.GetIPSlice("ipsl"); err != nil || len(got) != 3 || got[2].String() != "2.2.2.2" {
		t.Errorf("GetIPSlice = %v, %v", got, err)
	}
	if got, err := fs.GetIPv4Mask("mask"); err != nil || got.String() != "ffffff00" {
		t.Errorf("GetIPv4Mask = %v, %v", got, err)
	}
	if got, err := fs.GetIPNet("ipn"); err != nil || got.String() != "10.0.0.0/8" {
		t.Errorf("GetIPNet = %v, %v", got, err)
	}
	if got, err := fs.GetIPNetSlice("ipnsl"); err != nil || len(got) != 2 || got[1].String() != "2001:db8::/32" {
		t.Errorf("GetIPNetSlice = %v, %v", got, err)
	}
	if got, err := fs.GetBytesHex("bh"); err != nil || string(got) != "\xde\xad" {
		t.Errorf("GetBytesHex = %x, %v", got, err)
	}
	if got, err := fs.GetBytesBase64("bb"); err != nil || string(got) != "hello" {
		t.Errorf("GetBytesBase64 = %q, %v", got, err)
	}
	if got, err := fs.GetTime("tm"); err != nil || !got.Equal(*tm) {
		t.Errorf("GetTime = %v, %v", got, err)
	}
	var back netip.Addr
	if err := fs.GetText("txt", &back); err != nil || back != txt {
		t.Errorf("GetText = %v, %v", back, err)
	}
	// an ipNetSlice is not a SliceValue, as upstream's
	if _, ok := fs.Lookup("ipnsl").Value.(SliceValue); ok {
		t.Errorf("ipNetSlice value is a SliceValue")
	}
	if _, ok := fs.Lookup("ipsl").Value.(SliceValue); !ok {
		t.Errorf("ipSlice value is not a SliceValue")
	}
}

func TestParseIPv4MaskTable(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"255.255.255.0", "ffffff00"}, {"ffffff00", "ffffff00"}, {"FFFFFF00", "ffffff00"}, {"::ffff:255.0.0.0", "ff000000"},
		{"_f_f_f_f", "0f0f0f0f"}, {"00000000", "00000000"},
		{"zzzzzzzz", ""}, {"ffffff0", ""}, {"ffffff000", ""}, {"::1", ""}, {"", ""}, {"-1-1-1-1", ""}, {"ff00ff0g", ""}, {"1.2", ""},
	} {
		got := ParseIPv4Mask(c.in)
		if c.want == "" {
			if got != nil {
				t.Errorf("ParseIPv4Mask(%q) = %v, want nil", c.in, got)
			}
			continue
		}
		if got.String() != c.want {
			t.Errorf("ParseIPv4Mask(%q) = %v, want %s", c.in, got, c.want)
		}
	}
}
