package flagtypes

// Completer is implemented by Enum, EnumSlice and Union.
type Completer interface {
	Complete(toComplete string) (candidates []string, noSpace bool)
}

// Directive values of cobra's ShellCompDirective, a wire protocol printed to
// the shell scripts (cobra/completions.go:47-68; a test compares them with
// both cobras).
const (
	directiveNoSpace    = 2
	directiveNoFileComp = 4
)

// Completion adapts a Completer to cobra's CompletionFunc for any cobra
// (hamadryad's, the drop-in, upstream spf13/cobra) without importing it:
//
//	cmd.RegisterFlagCompletionFunc("filesystem",
//	    flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](fsFlag))
//
// Both type parameters are explicit, Go cannot infer them from the argument.
// The directive is NoFileComp, plus NoSpace when the Completer asks for it.
// Candidates are computed when the shell asks, not at registration.
func Completion[C any, D ~int](c Completer) func(C, []string, string) ([]string, D) {
	return func(_ C, _ []string, toComplete string) ([]string, D) {
		cands, noSpace := c.Complete(toComplete)
		if noSpace {
			return cands, D(directiveNoFileComp | directiveNoSpace)
		}
		return cands, D(directiveNoFileComp)
	}
}
