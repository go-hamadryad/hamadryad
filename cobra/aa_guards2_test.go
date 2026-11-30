package cobra

import "testing"

// Find skips the value of "-s word" but not the word after a short flag with a
// bare default ("-o"); an unknown short flag is treated as taking a value. An
// unknown word finds the command itself, in Find and in Traverse.
func TestFindAroundShortFlagsAndUnknownWords(t *testing.T) {
	build := func() (*Command, *Command) {
		root := &Command{Use: "root", Run: func(*Command, []string) {}}
		sub := &Command{Use: "sub", Run: func(*Command, []string) {}}
		root.AddCommand(sub)
		root.Flags().StringP("opt", "o", "", "")
		root.Flags().Lookup("opt").NoOptDefVal = "dflt"
		root.Flags().StringP("str", "s", "", "")
		return root, sub
	}
	for _, c := range []struct {
		args    []string
		wantSub bool
	}{
		{[]string{"-o", "sub"}, true},
		{[]string{"-s", "sub"}, false},
		{[]string{"-z", "sub"}, false},
		{[]string{"sub"}, true},
	} {
		root, sub := build()
		got, _, err := root.Find(c.args)
		if err != nil || (got == sub) != c.wantSub {
			t.Errorf("Find%v: got %q (%v), sub wanted %v", c.args, got.Name(), err, c.wantSub)
		}
	}
	root, _ := build()
	got, rest, err := root.Traverse([]string{"nosuch", "x"})
	if err != nil || got != root || len(rest) != 2 {
		t.Errorf("Traverse of an unknown word: %q %v %v", got.Name(), rest, err)
	}
	got, rest, err = root.Find([]string{"nosuch"})
	if got != root || len(rest) != 1 {
		t.Errorf("Find of an unknown word: %q %v %v", got.Name(), rest, err)
	}
}
