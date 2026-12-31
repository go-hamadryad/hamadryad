package cobra

import (
	"testing"

	flag "github.com/go-hamadryad/hamadryad/pflag"
)

// TestFastPathLeavesNormalizedTrees: the short start-up merges the persistent
// flags once less than upstream, which shows when a normalize function renames
// them, so it must decline every tree that has one, wherever it was set.
func TestFastPathLeavesNormalizedTrees(t *testing.T) {
	same := func(_ *flag.FlagSet, name string) flag.NormalizedName { return flag.NormalizedName(name) }
	for _, tc := range []struct {
		name string
		set  func(root, leaf *Command)
		fast bool
	}{
		{"no flag set", func(root, leaf *Command) {}, true},
		{"flag sets without a function", func(root, leaf *Command) {
			root.Flags().Bool("a", false, "")
			root.PersistentFlags().Bool("b", false, "")
			leaf.Flags().Bool("c", false, "")
			leaf.PersistentFlags().Bool("d", false, "")
		}, true},
		{"root flags", func(root, leaf *Command) { root.Flags().SetNormalizeFunc(same) }, false},
		{"root persistent flags", func(root, leaf *Command) { root.PersistentFlags().SetNormalizeFunc(same) }, false},
		{"leaf flags", func(root, leaf *Command) { leaf.Flags().SetNormalizeFunc(same) }, false},
		{"leaf persistent flags", func(root, leaf *Command) { leaf.PersistentFlags().SetNormalizeFunc(same) }, false},
		{"global on the root", func(root, leaf *Command) { root.SetGlobalNormalizationFunc(same) }, false},
		{"global on the leaf", func(root, leaf *Command) { leaf.SetGlobalNormalizationFunc(same) }, false},
		{"global, then new flag sets", func(root, leaf *Command) {
			leaf.SetGlobalNormalizationFunc(same)
			leaf.ResetFlags()
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func(*Command, []string) {}
			root, mid, leaf := &Command{Use: "root"}, &Command{Use: "mid"}, &Command{Use: "leaf", Run: run}
			mid.AddCommand(leaf)
			root.AddCommand(mid)
			tc.set(root, leaf)
			if got := root.initDefaultCommandsFast(nil); got != tc.fast {
				t.Errorf("short start-up taken: %v, want %v", got, tc.fast)
			}
		})
	}
}
