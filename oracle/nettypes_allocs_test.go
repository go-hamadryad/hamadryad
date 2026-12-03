package oracle

import (
	"net"
	"net/netip"
	"testing"
	"time"
)

// TestNetAllocsReport prints AllocsPerRun of define+parse of one flag of each
// new type, ours against upstream (run with -v), net of a String flag's define + parse. It fails only when ours
// allocates more than upstream.
func TestNetAllocsReport(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")
	cases := []struct {
		name string
		argv []string
		def  func(fs nset)
	}{
		{"IP", []string{"--x=1.2.3.4"}, func(fs nset) { fs.IP("x", nil, "") }},
		{"IPSlice", []string{"--x=1.2.3.4,::1"}, func(fs nset) { fs.IPSlice("x", nil, "") }},
		{"IPMask", []string{"--x=255.255.0.0"}, func(fs nset) { fs.IPMask("x", nil, "") }},
		{"IPNet", []string{"--x=10.0.0.0/8"}, func(fs nset) { fs.IPNet("x", *cidr, "") }},
		{"IPNetSlice", []string{"--x=10.0.0.0/8,::1/128"}, func(fs nset) { fs.IPNetSlice("x", nil, "") }},
		{"BytesHex", []string{"--x=dead"}, func(fs nset) { fs.BytesHex("x", nil, "") }},
		{"BytesBase64", []string{"--x=aGVsbG8="}, func(fs nset) { fs.BytesBase64("x", nil, "") }},
		{"Time", []string{"--x=2020-01-02"}, func(fs nset) { fs.Time("x", time.Time{}, timeFormats, "") }},
		{"TextVar", []string{"--x=::1"}, func(fs nset) { fs.TextVar(new(netip.Addr), "x", netip.Addr{}, "") }},
	}
	for _, c := range cases {
		var got [2]float64
		for i, im := range nimpls {
			// The cost of defining and parsing a String flag (NewFlagSet
			// included) is subtracted on each side: the shared define and
			// parse code is not the type's own, so a row counts only the
			// type's allocations.
			base := testing.AllocsPerRun(50, func() {
				fs := im.new()
				fs.String("x", "", "")
				_ = fs.Parse([]string{"--x=a"})
			})
			total := testing.AllocsPerRun(50, func() {
				fs := im.new()
				c.def(fs)
				_ = fs.Parse(c.argv)
			})
			got[i] = total - base
		}
		t.Logf("%-12s upstream %3.0f  ours %3.0f", c.name, got[0], got[1])
		if got[1] > got[0] {
			t.Errorf("%s: ours allocates %v, upstream %v", c.name, got[1], got[0])
		}
	}
}
