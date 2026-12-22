// Command fwimg-up is the fwimg-shaped pilot on upstream spf13/cobra. Its tree
// is the one of oracle/design5_profile_test.go. fwimg/ham is this file with the
// import line changed (TestPilotsMatch checks it) and fwimg/min is the same
// command line written by hand.
package main

import (
	"fmt"
	"os"

	"github.com/go-hamadryad/hamadryad/cobra"
	"github.com/go-hamadryad/hamadryad/tools/ceiling/internal/spec"
)

type opts struct {
	output, input, base, format, fitHash, fitAlign, fitPos, pad, maxSize, load, entry, name, arch string
	gapFill, padTo, ihexMode, srecAddrLen, timeFlag, manifest, uimageComp, uf2Family, vEndian     string
	fitExternal, useVaddr, crlf, srecCount, noVerify                                              bool
	fitAdd, only, remove, region                                                                  []string
	osCode, typeCode                                                                              uint8
	gapWarn                                                                                       uint64
	vWidth                                                                                        int
}

type hook struct{ f func(string) error }

func (h hook) String() string     { return "" }
func (h hook) Set(s string) error { return h.f(s) }
func (h hook) Type() string       { return "int" }

func RootCmd() *cobra.Command {
	var o opts
	cmd := &cobra.Command{
		Use: "fwimg [flags] INPUT", Short: "Convert an ELF into a flat binary", Long: spec.FwimgLong, Example: spec.FwimgExample,
		Args: func(c *cobra.Command, a []string) error {
			if v, _ := c.Flags().GetBool("version"); v {
				return nil
			}
			return cobra.ExactArgs(1)(c, a)
		},
		SilenceUsage: true, SilenceErrors: true,
		RunE: func(c *cobra.Command, args []string) error {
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
	fl.Var(hook{func(s string) error { return nil }}, "change-start", "add to the start address")
	ca := hook{func(s string) error { return nil }}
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
	cmd.AddCommand(subCmd("info FILE", 1), subCmd("verify (--manifest FILE) IMAGE", 3))
	return cmd
}

func subCmd(use string, extra int) *cobra.Command {
	var o opts
	cmd := &cobra.Command{
		Use: use, Short: "sub", Long: spec.FwimgLong, Example: spec.FwimgExample,
		Args: cobra.ExactArgs(1), SilenceUsage: true, SilenceErrors: true,
		RunE: func(*cobra.Command, []string) error { return nil },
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

func main() {
	if err := RootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "fwimg: %v\n", err)
		os.Exit(1)
	}
}
