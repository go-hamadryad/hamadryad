//go:build bridge

package main

import (
	goflag "flag"

	"github.com/spf13/pflag"
)

// The std flag interop as upstream spells it: methods of *pflag.FlagSet.
func addBridge(fs *pflag.FlagSet) {
	gf := goflag.NewFlagSet("go", goflag.ContinueOnError)
	gf.String("gostr", "gdef", "a std flag string")
	gf.Bool("gobool", false, "a std flag bool")
	fs.AddGoFlagSet(gf)
	other := goflag.NewFlagSet("one", goflag.ContinueOnError)
	other.Int("goint", 3, "a std flag int")
	fs.AddGoFlag(other.Lookup("goint"))
	back := goflag.NewFlagSet("back", goflag.ContinueOnError)
	fs.CopyToGoFlagSet(back)
	_ = pflag.PFlagFromGoFlag(gf.Lookup("gostr"))
}
