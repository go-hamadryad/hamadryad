package oracle

import (
	"bytes"
	"encoding"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

// nset is the part of a FlagSet that defines and reads the net, bytes, time
// and text flags. Every type in its signatures is from the standard library.
type nset interface {
	IPP(name, shorthand string, value net.IP, usage string) *net.IP
	IPVarP(p *net.IP, name, shorthand string, value net.IP, usage string)
	IPSliceP(name, shorthand string, value []net.IP, usage string) *[]net.IP
	IPMaskP(name, shorthand string, value net.IPMask, usage string) *net.IPMask
	IPNetP(name, shorthand string, value net.IPNet, usage string) *net.IPNet
	IPNetSliceP(name, shorthand string, value []net.IPNet, usage string) *[]net.IPNet
	BytesHexP(name, shorthand string, value []byte, usage string) *[]byte
	BytesBase64P(name, shorthand string, value []byte, usage string) *[]byte
	TimeP(name, shorthand string, value time.Time, formats []string, usage string) *time.Time
	TextVarP(p encoding.TextUnmarshaler, name, shorthand string, value encoding.TextMarshaler, usage string)

	String(name string, value string, usage string) *string

	IP(name string, value net.IP, usage string) *net.IP
	IPVar(p *net.IP, name string, value net.IP, usage string)
	IPSlice(name string, value []net.IP, usage string) *[]net.IP
	IPSliceVar(p *[]net.IP, name string, value []net.IP, usage string)
	IPSliceVarP(p *[]net.IP, name, shorthand string, value []net.IP, usage string)
	IPMask(name string, value net.IPMask, usage string) *net.IPMask
	IPMaskVar(p *net.IPMask, name string, value net.IPMask, usage string)
	IPMaskVarP(p *net.IPMask, name, shorthand string, value net.IPMask, usage string)
	IPNet(name string, value net.IPNet, usage string) *net.IPNet
	IPNetVar(p *net.IPNet, name string, value net.IPNet, usage string)
	IPNetVarP(p *net.IPNet, name, shorthand string, value net.IPNet, usage string)
	IPNetSlice(name string, value []net.IPNet, usage string) *[]net.IPNet
	IPNetSliceVar(p *[]net.IPNet, name string, value []net.IPNet, usage string)
	IPNetSliceVarP(p *[]net.IPNet, name, shorthand string, value []net.IPNet, usage string)
	BytesHex(name string, value []byte, usage string) *[]byte
	BytesHexVar(p *[]byte, name string, value []byte, usage string)
	BytesHexVarP(p *[]byte, name, shorthand string, value []byte, usage string)
	BytesBase64(name string, value []byte, usage string) *[]byte
	BytesBase64Var(p *[]byte, name string, value []byte, usage string)
	BytesBase64VarP(p *[]byte, name, shorthand string, value []byte, usage string)
	Time(name string, value time.Time, formats []string, usage string) *time.Time
	TimeVar(p *time.Time, name string, value time.Time, formats []string, usage string)
	TimeVarP(p *time.Time, name, shorthand string, value time.Time, formats []string, usage string)
	TextVar(p encoding.TextUnmarshaler, name string, value encoding.TextMarshaler, usage string)

	GetIP(name string) (net.IP, error)
	GetIPSlice(name string) ([]net.IP, error)
	GetIPv4Mask(name string) (net.IPMask, error)
	GetIPNet(name string) (net.IPNet, error)
	GetIPNetSlice(name string) ([]net.IPNet, error)
	GetBytesHex(name string) ([]byte, error)
	GetBytesBase64(name string) ([]byte, error)
	GetTime(name string) (time.Time, error)
	GetText(name string, out encoding.TextUnmarshaler) error
	GetInt(name string) (int, error)
	GetString(name string) (string, error)

	Parse(arguments []string) error
	SetOutput(w io.Writer)
	Set(name, value string) error
	FlagUsages() string
}

type nimpl struct {
	name  string
	new   func() nset
	value func(fs nset, name string) any
	mask  func(string) net.IPMask
}

var nimpls = []nimpl{
	{"upstream", func() nset { return upstream.NewFlagSet("t", upstream.ContinueOnError) },
		func(fs nset, name string) any {
			if f := fs.(*upstream.FlagSet).Lookup(name); f != nil {
				return f.Value
			}
			return nil
		}, upstream.ParseIPv4Mask},
	{"ours", func() nset { return ours.NewFlagSet("t", ours.ContinueOnError) },
		func(fs nset, name string) any {
			if f := fs.(*ours.FlagSet).Lookup(name); f != nil {
				return f.Value
			}
			return nil
		}, ours.ParseIPv4Mask},
}

var netFlags = []string{"ip", "ip0", "ipsl", "ipsl0", "mask", "ipn", "ipnsl", "bh", "bb", "tm", "tm2", "txt", "ttxt", "plain"}

var timeFormats = []string{time.RFC3339, "2006-01-02"}

func defineNet(fs nset) {
	fs.IPP("ip", "I", net.ParseIP("10.0.0.1"), "an ip")
	fs.IPP("ip0", "", nil, "a nil ip")
	fs.IPSliceP("ipsl", "", []net.IP{net.ParseIP("1.2.3.4"), net.ParseIP("::1")}, "ips")
	fs.IPSliceP("ipsl0", "", nil, "no ips")
	fs.IPMaskP("mask", "", net.IPv4Mask(255, 255, 0, 0), "a mask")
	_, n, _ := net.ParseCIDR("10.0.0.0/8")
	fs.IPNetP("ipn", "", *n, "a net")
	_, n6, _ := net.ParseCIDR("2001:db8::/32")
	fs.IPNetSliceP("ipnsl", "", []net.IPNet{*n, *n6}, "nets")
	fs.BytesHexP("bh", "", []byte{0xde, 0xad}, "hex bytes")
	fs.BytesBase64P("bb", "", []byte("hello"), "base64 bytes")
	fs.TimeP("tm", "", time.Time{}, timeFormats, "a time")
	fs.TimeP("tm2", "", time.Date(2020, 1, 2, 3, 4, 5, 6, time.UTC), timeFormats, "a time with a default")
	fs.TextVarP(new(netip.Addr), "txt", "", netip.MustParseAddr("1.2.3.4"), "text addr")
	fs.TextVarP(new(time.Time), "ttxt", "", time.Date(2021, 5, 6, 7, 8, 9, 0, time.UTC), "text time")
	fs.IPP("plain", "", net.IPv4(1, 2, 3, 4), "a plain ip")
}

func netGetters(fs nset, name string) string {
	var w strings.Builder
	add := func(kind string, v any, err error) {
		fmt.Fprintf(&w, "%s=%#v/%s ", kind, v, errText(err))
	}
	{
		v, err := fs.GetIP(name)
		add("ip", v, err)
	}
	{
		v, err := fs.GetIPSlice(name)
		add("ipsl", v, err)
	}
	{
		v, err := fs.GetIPv4Mask(name)
		add("mask", v, err)
	}
	{
		v, err := fs.GetIPNet(name)
		add("ipn", v, err)
	}
	{
		v, err := fs.GetIPNetSlice(name)
		add("ipnsl", v, err)
	}
	{
		v, err := fs.GetBytesHex(name)
		add("bh", v, err)
	}
	{
		v, err := fs.GetBytesBase64(name)
		add("bb", v, err)
	}
	{
		v, err := fs.GetTime(name)
		add("tm", v, err)
	}
	{
		var a netip.Addr
		err := fs.GetText(name, &a)
		add("txt", a, err)
	}
	{
		var a time.Time
		err := fs.GetText(name, &a)
		add("ttxt", a, err)
	}
	{
		v, err := fs.GetInt(name)
		add("int", v, err)
	}
	{
		v, err := fs.GetString(name)
		add("str", v, err)
	}
	return w.String()
}

func runNet(im nimpl, argv []string, ops []string) string {
	fs := im.new()
	var out bytes.Buffer
	fs.SetOutput(&out)
	defineNet(fs)
	var w strings.Builder
	fmt.Fprintf(&w, "err=%s\n", errText(fs.Parse(argv)))
	for _, name := range append(append([]string{}, netFlags...), "nope") {
		fmt.Fprintf(&w, "%s: %s\n", name, netGetters(fs, name))
		v := im.value(fs, name)
		if v == nil {
			continue
		}
		s := v.(valueOps)
		_, isSlice := v.(sliceOps)
		fmt.Fprintf(&w, "  type=%s string=%q slice=%v\n", s.Type(), s.String(), isSlice)
	}
	for _, op := range ops {
		name, val, _ := strings.Cut(op, "=")
		s, ok := im.value(fs, name).(sliceOps)
		if !ok {
			continue
		}
		e1 := s.Append(val)
		e2 := s.Replace(strings.Split(val, ";"))
		fmt.Fprintf(&w, "ops %s: %s %s %q %s\n", name, errText(e1), errText(e2), s.GetSlice(), s.String())
	}
	fmt.Fprintf(&w, "set %s %s %s\n", errText(fs.Set("ip", "1.1.1.1")), errText(fs.Set("nope", "1")), errText(fs.Set("mask", "zz")))
	fmt.Fprintf(&w, "usages=\n%soutput=%q\n", fs.FlagUsages(), out.String())
	return w.String()
}

var netValues = map[string][]string{
	"ip": {"1.2.3.4", "::1", " 1.2.3.4 ", "", "<nil>", "1.2.3", "1.2.3.4.5", "256.1.1.1", "fe80::1%eth0", "::ffff:1.2.3.4",
		"0:0:0:0:0:0:0:1", "x", "2001:db8::", "1.2.3.4/8", "01.2.3.4", "1.02.3.4", "\t::1\n"},
	"mask": {"255.255.255.0", "ffffff00", "FFFFFF00", "0xffffff00", "255.255.255.256", "::ffff:255.255.255.0", "::1", "", "ffffff0",
		"zzzzzzzz", "0x0x0x0x", "_f_f_f_f", "-1-1-1-1", "00000000", "ffffffff", "1.2.3.4", " 255.0.0.0", "ff00ff0g", "0b0b0b0b"},
	"ipn": {"10.0.0.0/8", "10.1.2.3/8", "::1/128", "2001:db8::/32", "1.2.3.4", "1.2.3.4/33", "1.2.3.4/", "/8", " 10.0.0.0/8 ", "",
		"x/8", "10.0.0.0/08", "1.2.3.4/-1", "::ffff:1.2.3.4/120", "10.0.0.0/8/9"},
	"ipsl": {"1.2.3.4,::1", "1.2.3.4", "", "1.2.3.4,", "x", "1.2.3.4, ::1", `"1.2.3.4","::1"`, "1.2.3.4,,::1", " ", "\n",
		"1.2.3.4\n::1", "'1.2.3.4'", ",1.2.3.4", "1.2.3.4;::1", "`1.2.3.4`,2001:db8::", "1.2.3.4,x"},
	"ipnsl": {"10.0.0.0/8,2001:db8::/32", "10.0.0.0/8", "", "10.0.0.0/8,", "x", "10.0.0.0/8, ::1/128", `"10.0.0.0/8"`, "1.2.3.4",
		"10.0.0.0/8,,10.0.0.0/9", " ", "\n", "'10.0.0.0/8'", ",10.0.0.0/8", "10.0.0.0/8;10.0.0.0/9", "10.0.0.0/8,x"},
	"bh": {"dead", "DEAD", "", "0", "dea", "zz", " dead ", "de ad", "0xdead", "DeAdBeEf", "de\nad", "0", "00", "abcdefABCDEF"},
	"bb": {"aGVsbG8=", "aGVsbG8", "", "a", "=", "aGVsbG8==", "aGVs bG8=", " aGVsbG8= ", "YQ==", "_-8=", "+/8=", "aGVsbG8=\n",
		"YQ=", "AAAA", "A"},
	"tm": {"2020-01-02T03:04:05Z", "2020-01-02", "2020-01-02T03:04:05+01:00", "2020-13-01", "", "x", " 2020-01-02 ",
		"2020-01-02T03:04:05.123456789Z", "0001-01-01T00:00:00Z", "0001-01-01", "2020-02-30", "2020-01-02T03:04:05",
		"2020-01-02T03:04:05-00:00", "2020-01-02T24:00:00Z"},
	"tm2":   {"2020-01-02T03:04:05Z", "2021-12-31"},
	"txt":   {"1.2.3.4", "::1", "", "x", "1.2.3.4%eth0", "fe80::1%eth0"},
	"ttxt":  {"2020-01-02T03:04:05Z", "x", "", "2020-01-02"},
	"ip0":   {"1.1.1.1"},
	"ipsl0": {"1.1.1.1,2.2.2.2", "3.3.3.3"},
	"plain": {"5.6.7.8"},
}

func netCases() (argvs [][]string, ops []string) {
	for _, f := range netFlags {
		vals := netValues[f]
		for _, v := range vals {
			argvs = append(argvs, []string{"--" + f + "=" + v})
			if strings.HasSuffix(f, "sl") {
				ops = append(ops, f+"="+v)
			}
		}
		argvs = append(argvs, []string{"--" + f}, []string{"--" + f, vals[0]})
		if len(vals) > 1 {
			argvs = append(argvs,
				[]string{"--" + f + "=" + vals[0], "--" + f + "=" + vals[1]},
				[]string{"--" + f + "=" + vals[1], "--" + f + "=" + vals[0], "--" + f + "=" + vals[0]})
		}
	}
	argvs = append(argvs, []string{"-I", "9.9.9.9"}, []string{"-I9.9.9.9"}, []string{"-I=9.9.9.9"}, []string{"-I", "x"}, []string{"-I"},
		[]string{"--ip=1.2.3.4", "--ipsl=1.1.1.1", "--ipnsl=10.0.0.0/8", "--mask=ffffff00", "--bh=ab", "--bb=YQ==", "--tm=2020-01-02", "--txt=::1"},
		[]string{"--ip=1.2.3.4", "--mask=x", "--bh=ab"})
	return argvs, ops
}

func mine(argv, ops []string) []string {
	var out []string
	for _, op := range ops {
		name, _, _ := strings.Cut(op, "=")
		for _, a := range argv {
			if strings.HasPrefix(a, "--"+name) {
				out = append(out, op)
				break
			}
		}
	}
	return out
}

func TestDifferentialNet(t *testing.T) {
	argvs, ops := netCases()
	for _, argv := range argvs {
		m := mine(argv, ops)
		want := runNet(nimpls[0], argv, m)
		got := runNet(nimpls[1], argv, m)
		if got != want {
			t.Errorf("argv=%q\n--- upstream\n%s--- ours\n%s", argv, want, got)
		}
	}
}

// TestDifferentialNetOps runs the slice Value methods on every value, from the
// default state, without a parse in between.
func TestDifferentialNetOps(t *testing.T) {
	_, ops := netCases()
	for _, op := range ops {
		want := runNet(nimpls[0], nil, []string{op, op})
		got := runNet(nimpls[1], nil, []string{op, op})
		if got != want {
			t.Errorf("op=%q\n--- upstream\n%s--- ours\n%s", op, want, got)
		}
	}
}

func TestDifferentialParseIPv4Mask(t *testing.T) {
	for _, v := range netValues["mask"] {
		w, g := fmt.Sprintf("%#v", nimpls[0].mask(v)), fmt.Sprintf("%#v", nimpls[1].mask(v))
		if w != g {
			t.Errorf("ParseIPv4Mask(%q): upstream %s, ours %s", v, w, g)
		}
	}
}

// TestDifferentialNetDefinitionForms runs every P/Var/VarP spelling and a
// shared variable, and compares what a program can read back.
func TestDifferentialNetDefinitionForms(t *testing.T) {
	run := func(fs nset) string {
		var out bytes.Buffer
		fs.SetOutput(&out)
		var ip net.IP
		var ipsl []net.IP
		var mask net.IPMask
		var n net.IPNet
		var nsl []net.IPNet
		var bh, bb []byte
		var tm time.Time
		var txt netip.Addr
		_, cidr, _ := net.ParseCIDR("192.168.0.0/16")
		fs.IPVar(&ip, "a", net.ParseIP("1.1.1.1"), "u")
		fs.IP("b", nil, "u")
		fs.IPSliceVar(&ipsl, "c", []net.IP{net.ParseIP("::1")}, "u")
		fs.IPSlice("d", nil, "u")
		fs.IPSliceVarP(&ipsl, "e", "e", nil, "u")
		fs.IPMaskVar(&mask, "f", net.CIDRMask(8, 32), "u")
		fs.IPMask("g", net.CIDRMask(24, 32), "u")
		fs.IPMaskVarP(&mask, "h", "h", nil, "u")
		fs.IPNetVar(&n, "i", *cidr, "u")
		fs.IPNet("j", *cidr, "u")
		fs.IPNetVarP(&n, "k", "k", *cidr, "u")
		fs.IPNetSliceVar(&nsl, "l", []net.IPNet{*cidr}, "u")
		fs.IPNetSlice("m", nil, "u")
		fs.IPNetSliceVarP(&nsl, "n", "n", nil, "u")
		fs.BytesHexVar(&bh, "o", []byte{1}, "u")
		fs.BytesHex("p", nil, "u")
		fs.BytesHexVarP(&bh, "q", "q", []byte{255}, "u")
		fs.BytesBase64Var(&bb, "r", []byte{1}, "u")
		fs.BytesBase64("s", nil, "u")
		fs.BytesBase64VarP(&bb, "t", "t", []byte{255}, "u")
		fs.TimeVar(&tm, "u", time.Time{}, timeFormats, "u")
		fs.Time("v", time.Unix(0, 0).UTC(), timeFormats, "u")
		fs.TimeVarP(&tm, "w", "w", time.Time{}, nil, "u")
		fs.TextVar(&txt, "x", netip.MustParseAddr("::1"), "u")
		var w strings.Builder
		for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u", "v", "w", "x"} {
			fmt.Fprintf(&w, "%s: %s\n", name, netGetters(fs, name))
		}
		fmt.Fprintf(&w, "%v %v %v %v %v %v %v %v %v %v %v %v\n", ip, ipsl, mask, n, nsl, bh, bb, tm, txt,
			errText(fs.Set("w", "2020-01-02")), errText(fs.Set("x", "bad")), errText(fs.Set("u", "2020-01-02")))
		fmt.Fprintf(&w, "%s", fs.FlagUsages())
		return w.String()
	}
	want, got := run(nimpls[0].new()), run(nimpls[1].new())
	if want != got {
		t.Errorf("\n--- upstream\n%s--- ours\n%s", want, got)
	}
}

// TestDifferentialTextPanics: the same wrong calls panic with the same text.
func TestDifferentialTextPanics(t *testing.T) {
	try := func(fn func()) (msg string) {
		defer func() { msg = fmt.Sprint(recover()) }()
		fn()
		return "no panic"
	}
	cases := []func(fs nset){
		func(fs nset) { fs.TextVar(valText{}, "x", valText{}, "u") },
		func(fs nset) { fs.TextVar(new(time.Time), "x", netip.Addr{}, "u") },
		func(fs nset) { fs.TextVar(new(netip.Addr), "x", time.Time{}, "u") },
		func(fs nset) { fs.TextVar(new(netip.Addr), "x", new(netip.Addr), "u") },
	}
	for i, c := range cases {
		want := try(func() { c(nimpls[0].new()) })
		got := try(func() { c(nimpls[1].new()) })
		if want != got {
			t.Errorf("case %d: upstream %q, ours %q", i, want, got)
		}
	}
}

// TestDifferentialNetControl proves the dump tells two runs apart.
func TestDifferentialNetControl(t *testing.T) {
	for _, im := range nimpls {
		a := runNet(im, []string{"--ip=1.2.3.4"}, nil)
		b := runNet(im, []string{"--ip=1.2.3.5"}, nil)
		c := runNet(im, []string{"--ipsl=1.1.1.1,::2"}, []string{"ipsl=3.3.3.3"})
		if a == b || !strings.Contains(a, `ip=net.IP{0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0xff, 0x1, 0x2, 0x3, 0x4}/<nil>`) ||
			!strings.Contains(c, "ops ipsl:") || !strings.Contains(a, "trying to get ipMask value of flag of type ip") ||
			!strings.Contains(a, "flag accessed but not defined: nope") {
			t.Errorf("%s: the dump does not show the parse result:\n%s\n%s", im.name, a, c)
		}
	}
}

// valText is a TextUnmarshaler that is not a pointer.
type valText struct{}

func (valText) MarshalText() ([]byte, error) { return nil, nil }
func (valText) UnmarshalText([]byte) error   { return nil }
