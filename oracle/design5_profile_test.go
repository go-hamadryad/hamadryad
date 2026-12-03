package oracle

// Start-up allocation profile of a pilot-like tree, for the compile-time tree
// design (design/compile-time-tree.md). The tree is go-binfmt/fwimg's
// (cmd/fwimg/main.go newRoot and cmd/fwimg/info.go infoCmd/verifyCmd at
// origin/main, 2026-12-02): the same Use, Short, Long, Example and flag
// definitions, with RunE reduced to what --version does. It is built once with
// upstream cobra and once with ours; TestDesign5Allocs prints both counts, and
// BenchmarkDesign5* exist to be run under -memprofile -memprofilerate=1.

import (
	"fmt"
	"io"
	"testing"
	"time"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

const (
	d5Long = `fwimg converts an image for a target that is loaded at a fixed address from one
format to another: ELF, Intel HEX, Motorola S-record, legacy U-Boot uImage or
a raw binary in; a flat binary (like objcopy -O binary), a Motorola S-record
(objcopy -O srec), an Intel HEX file (objcopy -O ihex) or a legacy U-Boot
uImage (like mkimage) out. No binutils, no U-Boot tools.`
	d5Example = `  fwimg -O binary -o kernel.img kernel.elf
  fwimg info uImage`
)

type d5opts struct {
	output, input, base, format, fitHash, fitAlign, fitPos, pad, maxSize, load, entry, name, arch string
	gapFill, padTo, ihexMode, srecAddrLen, timeFlag, manifest, uimageComp, uf2Family, vEndian     string
	fitExternal, useVaddr, crlf, srecCount, noVerify                                              bool
	fitAdd, only, remove, region                                                                  []string
	osCode, typeCode                                                                              uint8
	gapWarn                                                                                       uint64
	vWidth                                                                                        int
}

type d5hook struct{ f func(string) error }

func (h d5hook) String() string     { return "" }
func (h d5hook) Set(s string) error { return h.f(s) }
func (h d5hook) Type() string       { return "int" }

// The flag-definition bodies below are identical for both libraries; only the
// cobra package differs.

func d5RootOurs(sub bool) *ours.Command {
	var o d5opts
	cmd := &ours.Command{
		Use: "fwimg [flags] INPUT", Short: "Convert an ELF into a flat binary", Long: d5Long, Example: d5Example,
		Args: func(c *ours.Command, a []string) error {
			if v, _ := c.Flags().GetBool("version"); v {
				return nil
			}
			return ours.ExactArgs(1)(c, a)
		},
		SilenceUsage: true, SilenceErrors: true,
		RunE: func(c *ours.Command, args []string) error {
			if v, _ := c.Flags().GetBool("version"); v {
				fmt.Fprintf(c.OutOrStdout(), "fwimg %s\n", "dev")
			}
			return nil
		},
	}
	fl := cmd.Flags()
	fl.Bool("version", false, "print the version")
	fl.StringVarP(&o.output, "output", "o", "", "output file (required)")
	fl.StringVarP(&o.input, "input-target", "I", "", "input format")
	fl.StringVar(&o.base, "base", "", "load address of a raw binary input")
	fl.StringVarP(&o.format, "output-target", "O", "binary", "output format")
	fl.StringVar(&o.fitHash, "fit-hash", "sha256", "fit: hash algorithms")
	fl.BoolVar(&o.fitExternal, "fit-external", false, "fit: keep the images after the device tree")
	fl.StringVar(&o.fitAlign, "fit-align", "", "fit: alignment")
	fl.StringVar(&o.fitPos, "fit-position", "", "fit: absolute position")
	fl.StringArrayVar(&o.fitAdd, "fit-add", nil, "fit: add an image")
	fl.BoolVar(&o.useVaddr, "use-vaddr", false, "place segments by virtual address")
	fl.StringVar(&o.pad, "pad", "", "gap fill byte")
	fl.StringVar(&o.maxSize, "max-size", "", "largest image")
	fl.StringVar(&o.load, "load", "", "load address")
	fl.StringVar(&o.entry, "entry", "", "entry address")
	fl.StringVar(&o.name, "name", "", "image name")
	fl.StringVar(&o.arch, "uimage-arch", "", "uimage arch")
	fl.Uint8Var(&o.osCode, "uimage-os", 0, "uimage OS code")
	fl.Uint8Var(&o.typeCode, "uimage-type", 0, "uimage type code")
	fl.StringVar(&o.entry, "set-start", "", "alias of --entry")
	fl.StringVar(&o.gapFill, "gap-fill", "", "fill the gaps")
	fl.StringVar(&o.padTo, "pad-to", "", "pad the image")
	fl.Var(d5hook{func(s string) error { return nil }}, "change-start", "add to the start address")
	ca := d5hook{func(s string) error { return nil }}
	fl.Var(ca, "change-addresses", "add to every section address")
	fl.Var(ca, "adjust-vma", "alias of --change-addresses")
	fl.StringArrayVarP(&o.only, "only-section", "j", nil, "keep only the sections")
	fl.StringArrayVarP(&o.remove, "remove-section", "R", nil, "drop the sections")
	fl.BoolVar(&o.crlf, "crlf", false, "end the lines with CR LF")
	fl.StringVar(&o.ihexMode, "ihex-mode", "linear", "Intel HEX address records")
	fl.StringVar(&o.srecAddrLen, "srec-addr-len", "32", "S-record address length")
	fl.BoolVar(&o.srecCount, "srec-count", false, "write an S5/S6 count record")
	fl.StringArrayVar(&o.region, "region", nil, "memory region")
	fl.Uint64Var(&o.gapWarn, "gap-warn", 8, "warn on stderr")
	fl.BoolVar(&o.noVerify, "no-verify", false, "do not read the output back")
	fl.StringVar(&o.timeFlag, "time", "", "uimage creation time")
	fl.StringVar(&o.manifest, "manifest", "", "write a JSON manifest")
	fl.StringVar(&o.uimageComp, "uimage-comp", "none", "uimage payload compression")
	fl.StringVar(&o.uf2Family, "uf2-family", "", "UF2 family")
	fl.IntVar(&o.vWidth, "verilog-data-width", 1, "Verilog data width")
	fl.StringVar(&o.vEndian, "verilog-endian", "", "Verilog byte order")
	if sub {
		cmd.AddCommand(d5SubOurs("info FILE", 1), d5SubOurs("verify (--manifest FILE) IMAGE", 3))
	}
	return cmd
}

func d5SubOurs(use string, extra int) *ours.Command {
	var o d5opts
	cmd := &ours.Command{
		Use: use, Short: "sub", Long: d5Long, Example: d5Example,
		Args: ours.ExactArgs(1), SilenceUsage: true, SilenceErrors: true,
		RunE: func(*ours.Command, []string) error { return nil },
	}
	fl := cmd.Flags()
	fl.StringVarP(&o.input, "input-target", "I", "", "input format")
	fl.IntVar(&o.vWidth, "verilog-data-width", 1, "data width")
	fl.StringVar(&o.vEndian, "verilog-endian", "", "byte order")
	fl.StringVar(&o.base, "base", "", "load address")
	fl.BoolVar(&o.useVaddr, "use-vaddr", false, "place ELF segments by virtual address")
	fl.StringVar(&o.maxSize, "max-size", "", "largest image")
	if extra == 1 {
		fl.BoolVar(&o.crlf, "json", false, "print the manifest")
	} else {
		fl.StringVar(&o.manifest, "manifest", "", "the manifest")
		fl.BoolVar(&o.crlf, "require-hash", false, "FIT: refuse")
		fl.BoolVar(&o.srecCount, "allow-signatures", false, "FIT: accept")
	}
	return cmd
}

func d5RootUp(sub bool) *upstream.Command {
	var o d5opts
	cmd := &upstream.Command{
		Use: "fwimg [flags] INPUT", Short: "Convert an ELF into a flat binary", Long: d5Long, Example: d5Example,
		Args: func(c *upstream.Command, a []string) error {
			if v, _ := c.Flags().GetBool("version"); v {
				return nil
			}
			return upstream.ExactArgs(1)(c, a)
		},
		SilenceUsage: true, SilenceErrors: true,
		RunE: func(c *upstream.Command, args []string) error {
			if v, _ := c.Flags().GetBool("version"); v {
				fmt.Fprintf(c.OutOrStdout(), "fwimg %s\n", "dev")
			}
			return nil
		},
	}
	fl := cmd.Flags()
	fl.Bool("version", false, "print the version")
	fl.StringVarP(&o.output, "output", "o", "", "output file (required)")
	fl.StringVarP(&o.input, "input-target", "I", "", "input format")
	fl.StringVar(&o.base, "base", "", "load address of a raw binary input")
	fl.StringVarP(&o.format, "output-target", "O", "binary", "output format")
	fl.StringVar(&o.fitHash, "fit-hash", "sha256", "fit: hash algorithms")
	fl.BoolVar(&o.fitExternal, "fit-external", false, "fit: keep the images after the device tree")
	fl.StringVar(&o.fitAlign, "fit-align", "", "fit: alignment")
	fl.StringVar(&o.fitPos, "fit-position", "", "fit: absolute position")
	fl.StringArrayVar(&o.fitAdd, "fit-add", nil, "fit: add an image")
	fl.BoolVar(&o.useVaddr, "use-vaddr", false, "place segments by virtual address")
	fl.StringVar(&o.pad, "pad", "", "gap fill byte")
	fl.StringVar(&o.maxSize, "max-size", "", "largest image")
	fl.StringVar(&o.load, "load", "", "load address")
	fl.StringVar(&o.entry, "entry", "", "entry address")
	fl.StringVar(&o.name, "name", "", "image name")
	fl.StringVar(&o.arch, "uimage-arch", "", "uimage arch")
	fl.Uint8Var(&o.osCode, "uimage-os", 0, "uimage OS code")
	fl.Uint8Var(&o.typeCode, "uimage-type", 0, "uimage type code")
	fl.StringVar(&o.entry, "set-start", "", "alias of --entry")
	fl.StringVar(&o.gapFill, "gap-fill", "", "fill the gaps")
	fl.StringVar(&o.padTo, "pad-to", "", "pad the image")
	fl.Var(d5hook{func(s string) error { return nil }}, "change-start", "add to the start address")
	ca := d5hook{func(s string) error { return nil }}
	fl.Var(ca, "change-addresses", "add to every section address")
	fl.Var(ca, "adjust-vma", "alias of --change-addresses")
	fl.StringArrayVarP(&o.only, "only-section", "j", nil, "keep only the sections")
	fl.StringArrayVarP(&o.remove, "remove-section", "R", nil, "drop the sections")
	fl.BoolVar(&o.crlf, "crlf", false, "end the lines with CR LF")
	fl.StringVar(&o.ihexMode, "ihex-mode", "linear", "Intel HEX address records")
	fl.StringVar(&o.srecAddrLen, "srec-addr-len", "32", "S-record address length")
	fl.BoolVar(&o.srecCount, "srec-count", false, "write an S5/S6 count record")
	fl.StringArrayVar(&o.region, "region", nil, "memory region")
	fl.Uint64Var(&o.gapWarn, "gap-warn", 8, "warn on stderr")
	fl.BoolVar(&o.noVerify, "no-verify", false, "do not read the output back")
	fl.StringVar(&o.timeFlag, "time", "", "uimage creation time")
	fl.StringVar(&o.manifest, "manifest", "", "write a JSON manifest")
	fl.StringVar(&o.uimageComp, "uimage-comp", "none", "uimage payload compression")
	fl.StringVar(&o.uf2Family, "uf2-family", "", "UF2 family")
	fl.IntVar(&o.vWidth, "verilog-data-width", 1, "Verilog data width")
	fl.StringVar(&o.vEndian, "verilog-endian", "", "Verilog byte order")
	if sub {
		cmd.AddCommand(d5SubUp("info FILE", 1), d5SubUp("verify (--manifest FILE) IMAGE", 3))
	}
	return cmd
}

func d5SubUp(use string, extra int) *upstream.Command {
	var o d5opts
	cmd := &upstream.Command{
		Use: use, Short: "sub", Long: d5Long, Example: d5Example,
		Args: upstream.ExactArgs(1), SilenceUsage: true, SilenceErrors: true,
		RunE: func(*upstream.Command, []string) error { return nil },
	}
	fl := cmd.Flags()
	fl.StringVarP(&o.input, "input-target", "I", "", "input format")
	fl.IntVar(&o.vWidth, "verilog-data-width", 1, "data width")
	fl.StringVar(&o.vEndian, "verilog-endian", "", "byte order")
	fl.StringVar(&o.base, "base", "", "load address")
	fl.BoolVar(&o.useVaddr, "use-vaddr", false, "place ELF segments by virtual address")
	fl.StringVar(&o.maxSize, "max-size", "", "largest image")
	if extra == 1 {
		fl.BoolVar(&o.crlf, "json", false, "print the manifest")
	} else {
		fl.StringVar(&o.manifest, "manifest", "", "the manifest")
		fl.BoolVar(&o.crlf, "require-hash", false, "FIT: refuse")
		fl.BoolVar(&o.srecCount, "allow-signatures", false, "FIT: accept")
	}
	return cmd
}

func d5RunOurs(sub bool, args ...string) {
	c := d5RootOurs(sub)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	_ = c.Execute()
}

func d5RunUp(sub bool, args ...string) {
	c := d5RootUp(sub)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	_ = c.Execute()
}

// The replystamp shape (fleettools v0.207.2 cmd/replystamp/main.go:331 and
// internal/cli/cli.go:139): six root flags, interspersed off, a help func, one
// subcommand with one flag. --pretool goes through this tree before every tool
// call of every session; --clock never reaches cobra (main.go:184).
func d5StampOurs() *ours.Command {
	var s string
	var b1, b2 bool
	var d time.Duration
	var n, last int
	c := &ours.Command{Use: "replystamp", Short: "s", Long: "l", Args: ours.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true}
	c.Flags().SetInterspersed(false)
	c.SetHelpFunc(func(cmd *ours.Command, _ []string) { fmt.Fprintln(cmd.ErrOrStderr(), cmd.Long) })
	c.Flags().StringVar(&s, "transcript", "", "u")
	c.Flags().Bool("clock", false, "u")
	c.Flags().BoolVar(&b1, "hook", false, "u")
	c.Flags().BoolVar(&b2, "pretool", false, "u")
	c.Flags().DurationVar(&d, "tolerance", 3*time.Hour, "u")
	c.Flags().IntVar(&n, "max-blocks", 2, "u")
	c.RunE = func(*ours.Command, []string) error { return nil }
	w := &ours.Command{Use: "why [--last N]", Short: "w", Args: ours.NoArgs, SilenceUsage: true, RunE: func(*ours.Command, []string) error { return nil }}
	w.Flags().IntVar(&last, "last", 1, "u")
	c.AddCommand(w)
	return c
}

func d5StampUp() *upstream.Command {
	var s string
	var b1, b2 bool
	var d time.Duration
	var n, last int
	c := &upstream.Command{Use: "replystamp", Short: "s", Long: "l", Args: upstream.ArbitraryArgs, SilenceUsage: true, SilenceErrors: true}
	c.Flags().SetInterspersed(false)
	c.SetHelpFunc(func(cmd *upstream.Command, _ []string) { fmt.Fprintln(cmd.ErrOrStderr(), cmd.Long) })
	c.Flags().StringVar(&s, "transcript", "", "u")
	c.Flags().Bool("clock", false, "u")
	c.Flags().BoolVar(&b1, "hook", false, "u")
	c.Flags().BoolVar(&b2, "pretool", false, "u")
	c.Flags().DurationVar(&d, "tolerance", 3*time.Hour, "u")
	c.Flags().IntVar(&n, "max-blocks", 2, "u")
	c.RunE = func(*upstream.Command, []string) error { return nil }
	w := &upstream.Command{Use: "why [--last N]", Short: "w", Args: upstream.NoArgs, SilenceUsage: true, RunE: func(*upstream.Command, []string) error { return nil }}
	w.Flags().IntVar(&last, "last", 1, "u")
	c.AddCommand(w)
	return c
}

func d5StampRunOurs(args ...string) {
	c := d5StampOurs()
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	_ = c.Execute()
}

func d5StampRunUp(args ...string) {
	c := d5StampUp()
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	c.SetArgs(args)
	_ = c.Execute()
}

func TestDesign5Allocs(t *testing.T) {
	rows := []struct {
		name     string
		ours, up func()
	}{
		{"build(sub)", func() { _ = d5RootOurs(true) }, func() { _ = d5RootUp(true) }},
		{"build(nosub)", func() { _ = d5RootOurs(false) }, func() { _ = d5RootUp(false) }},
		{"--version(nosub)", func() { d5RunOurs(false, "--version") }, func() { d5RunUp(false, "--version") }},
		{"--version(sub)", func() { d5RunOurs(true, "--version") }, func() { d5RunUp(true, "--version") }},
		{"--help(sub)", func() { d5RunOurs(true, "--help") }, func() { d5RunUp(true, "--help") }},
		{"info x(sub)", func() { d5RunOurs(true, "info", "x") }, func() { d5RunUp(true, "info", "x") }},
		{"stamp build", func() { _ = d5StampOurs() }, func() { _ = d5StampUp() }},
		{"stamp --pretool", func() { d5StampRunOurs("--pretool") }, func() { d5StampRunUp("--pretool") }},
		{"stamp --hook", func() { d5StampRunOurs("--hook") }, func() { d5StampRunUp("--hook") }},
	}
	for _, r := range rows {
		o := testing.AllocsPerRun(200, r.ours)
		u := testing.AllocsPerRun(200, r.up)
		t.Logf("DESIGN5 %-18s ours=%4.0f upstream=%4.0f", r.name, o, u)
	}
}

// TestDesign5ProfileAnchor allocates nothing. It exists so that a profile run
// can select one test that adds nothing to the memory profile:
//
//	gotest -run TestDesign5ProfileAnchor -bench BenchmarkDesign5VersionSubOurs \
//	  -benchtime 2000x -memprofilerate 1 -memprofile v.prof .
func TestDesign5ProfileAnchor(t *testing.T) {}

func BenchmarkDesign5VersionOurs(b *testing.B) {
	for b.Loop() {
		d5RunOurs(false, "--version")
	}
}

func BenchmarkDesign5VersionUp(b *testing.B) {
	for b.Loop() {
		d5RunUp(false, "--version")
	}
}

func BenchmarkDesign5VersionSubUp(b *testing.B) {
	for b.Loop() {
		d5RunUp(true, "--version")
	}
}

func BenchmarkDesign5VersionSubOurs(b *testing.B) {
	for b.Loop() {
		d5RunOurs(true, "--version")
	}
}

func BenchmarkDesign5BuildOurs(b *testing.B) {
	for b.Loop() {
		_ = d5RootOurs(false)
	}
}
