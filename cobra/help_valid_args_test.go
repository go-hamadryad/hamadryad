package cobra

import "testing"

// The help command completes the names of the commands under the path given,
// and nothing, without file completion, when the path names no command.
func TestHelpCommandValidArgs(t *testing.T) {
	root := &Command{Use: "root", Run: func(*Command, []string) {}}
	root.AddCommand(&Command{Use: "alpha", Short: "A", Run: func(*Command, []string) {}})
	h := root.newHelpCommand()
	root.AddCommand(h)

	got, dir := h.ValidArgsFunction(h, []string{"nope", "x"}, "")
	if got != nil || dir != ShellCompDirectiveNoFileComp {
		t.Errorf("unknown path: %v %v, want nil and NoFileComp", got, dir)
	}
	// An error from Find that is an unknown command below an existing one.
	got, dir = h.ValidArgsFunction(root, []string{"alpha", "zzz"}, "")
	if got != nil || dir != ShellCompDirectiveNoFileComp {
		t.Errorf("unknown below alpha: %v %v, want nil and NoFileComp", got, dir)
	}
	got, dir = h.ValidArgsFunction(root, nil, "al")
	if len(got) != 1 || dir != ShellCompDirectiveNoFileComp {
		t.Errorf("prefix al: %v %v, want one completion", got, dir)
	}
}
