package oracle

import (
	"bytes"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"
)

// diffOne runs one input through the flag defined by def, in upstream and in
// ours, and returns what each shows: the error of Set, of Parse, the Value's
// String and the getter's result. A fuzz target fails when they differ.
func diffOne(def func(fs nset), get func(fs nset) string, input string) [2]string {
	var res [2]string
	for i, im := range nimpls {
		fs := im.new()
		var out bytes.Buffer
		fs.SetOutput(&out)
		def(fs)
		setErr := errText(fs.Set("x", input))
		str := ""
		if v, ok := im.value(fs, "x").(valueOps); ok {
			str = v.String()
		}
		res[i] = fmt.Sprintf("set=%s string=%q get=%s", setErr, str, get(fs))

		fs2 := im.new()
		fs2.SetOutput(&bytes.Buffer{})
		def(fs2)
		res[i] += fmt.Sprintf(" parse=%s get=%s", errText(fs2.Parse([]string{"--x=" + input})), get(fs2))
	}
	return res
}

func fuzzDiff(f *testing.F, seeds []string, def func(fs nset), get func(fs nset) string) {
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		r := diffOne(def, get, input)
		if r[0] != r[1] {
			t.Errorf("input %q:\n upstream %s\n ours     %s", input, r[0], r[1])
		}
	})
}

func gotErr[T any](v T, err error) string { return fmt.Sprintf("%#v/%s", v, errText(err)) }

func FuzzDiffIP(f *testing.F) {
	fuzzDiff(f, netValues["ip"], func(fs nset) { fs.IP("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetIP("x")) })
}

func FuzzDiffIPMask(f *testing.F) {
	fuzzDiff(f, netValues["mask"], func(fs nset) { fs.IPMask("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetIPv4Mask("x")) })
}

func FuzzDiffIPNet(f *testing.F) {
	fuzzDiff(f, netValues["ipn"], func(fs nset) { fs.IPNet("x", net.IPNet{}, "") },
		func(fs nset) string { return gotErr(fs.GetIPNet("x")) })
}

func FuzzDiffIPSlice(f *testing.F) {
	fuzzDiff(f, netValues["ipsl"], func(fs nset) { fs.IPSlice("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetIPSlice("x")) })
}

func FuzzDiffIPNetSlice(f *testing.F) {
	fuzzDiff(f, netValues["ipnsl"], func(fs nset) { fs.IPNetSlice("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetIPNetSlice("x")) })
}

func FuzzDiffBytesHex(f *testing.F) {
	fuzzDiff(f, netValues["bh"], func(fs nset) { fs.BytesHex("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetBytesHex("x")) })
}

func FuzzDiffBytesBase64(f *testing.F) {
	fuzzDiff(f, netValues["bb"], func(fs nset) { fs.BytesBase64("x", nil, "") },
		func(fs nset) string { return gotErr(fs.GetBytesBase64("x")) })
}

// FuzzDiffTextVar drives TextVar over a netip.Addr (a TextUnmarshaler).
func FuzzDiffTextVar(f *testing.F) {
	var p *netip.Addr
	fuzzDiff(f, []string{"::1", "1.2.3.4", "", "fe80::1%eth0", "1.2.3"},
		func(fs nset) { p = new(netip.Addr); fs.TextVar(p, "x", netip.Addr{}, "") },
		func(fs nset) string { return fmt.Sprintf("%#v", *p) })
}

func FuzzDiffTime(f *testing.F) {
	fuzzDiff(f, netValues["tm"], func(fs nset) { fs.Time("x", time.Time{}, timeFormats, "") },
		func(fs nset) string { return gotErr(fs.GetTime("x")) })
}
