package oracle

// LocalFlags and InheritedFlags return a set cached across calls. A
// normalization function a caller installs on that set must survive the next
// call when the command has no global one, and the set keeps its sort.

import (
	"fmt"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	opflag "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/cobra"
	upflag "github.com/spf13/pflag"
)

// The global normalization function reaches the local and inherited sets the
// command builds for itself.
func TestCobraGlobalNormalizerReachesDerivedSets(t *testing.T) {
	u := &upstream.Command{Use: "root"}
	us := &upstream.Command{Use: "sub", Run: func(*upstream.Command, []string) {}}
	u.AddCommand(us)
	u.PersistentFlags().String("p-x", "", "p")
	us.Flags().String("l-y", "", "l")
	us.SetGlobalNormalizationFunc(func(_ *upflag.FlagSet, n string) upflag.NormalizedName {
		return upflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	})

	o := &ours.Command{Use: "root"}
	os2 := &ours.Command{Use: "sub", Run: func(*ours.Command, []string) {}}
	o.AddCommand(os2)
	o.PersistentFlags().String("p-x", "", "p")
	os2.Flags().String("l-y", "", "l")
	os2.SetGlobalNormalizationFunc(func(_ *opflag.FlagSet, n string) opflag.NormalizedName {
		return opflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	})

	uw := fmt.Sprint(us.LocalFlags().Lookup("l_y") != nil, us.InheritedFlags().Lookup("p_x") != nil)
	ow := fmt.Sprint(os2.LocalFlags().Lookup("l_y") != nil, os2.InheritedFlags().Lookup("p_x") != nil)
	if uw != ow {
		t.Errorf("upstream %s, ours %s", uw, ow)
	}
	if ow != "true true" {
		t.Errorf("control: the global normalizer did not reach the derived sets: %s", ow)
	}
}

func TestCobraCachedFlagSetsKeepTheirNormalizer(t *testing.T) {
	u := &upstream.Command{Use: "root"}
	us := &upstream.Command{Use: "sub", Run: func(*upstream.Command, []string) {}}
	u.AddCommand(us)
	u.PersistentFlags().String("p-x", "", "p")
	us.Flags().String("l-y", "", "l")

	o := &ours.Command{Use: "root"}
	os2 := &ours.Command{Use: "sub", Run: func(*ours.Command, []string) {}}
	o.AddCommand(os2)
	o.PersistentFlags().String("p-x", "", "p")
	os2.Flags().String("l-y", "", "l")

	un := func(_ *upflag.FlagSet, n string) upflag.NormalizedName {
		return upflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	}
	on := func(_ *opflag.FlagSet, n string) opflag.NormalizedName {
		return opflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
	}

	ul := us.LocalFlags()
	ul.SetNormalizeFunc(un)
	us.LocalFlags()
	ui := us.InheritedFlags()
	ui.SetNormalizeFunc(un)
	us.InheritedFlags()

	ol := os2.LocalFlags()
	ol.SetNormalizeFunc(on)
	os2.LocalFlags()
	oi := os2.InheritedFlags()
	oi.SetNormalizeFunc(on)
	os2.InheritedFlags()

	uw := fmt.Sprint(ul.Lookup("l_y") != nil, ui.Lookup("p_x") != nil)
	ow := fmt.Sprint(ol.Lookup("l_y") != nil, oi.Lookup("p_x") != nil)
	if uw != ow {
		t.Errorf("upstream %s, ours %s", uw, ow)
	}
	if ow != "true true" {
		t.Errorf("control: the normalizer did not survive: %s", ow)
	}
}
