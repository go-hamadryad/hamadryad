package oracle

// API-level differential: no Execute, the accessors and helpers of every
// command in a tree are read on both packages and compared.

import (
	"fmt"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	upstream "github.com/spf13/cobra"
)

var probeFlagNames = []string{"verbose", "name", "level", "out", "rootlocal", "help", "version", "port", "pers_flag", "pers-flag", "nosuch"}

func udumpAPI(c *upstream.Command, b *strings.Builder) {
	fmt.Fprintf(b, "== %s\n", c.CommandPath())
	fmt.Fprintf(b, "usage=%q\n", c.UsageString())
	fmt.Fprintf(b, "useline=%q name=%q display=%q\n", c.UseLine(), c.Name(), c.DisplayName())
	fmt.Fprintf(b, "pad=%d %d %d\n", c.UsagePadding(), c.CommandPathPadding(), c.NamePadding())
	fmt.Fprintf(b, "tmpl=%q %q %q\n", c.UsageTemplate(), c.HelpTemplate(), c.VersionTemplate())
	fmt.Fprintf(b, "errprefix=%q\n", c.ErrPrefix())
	fmt.Fprintf(b, "local=%q\ninherited=%q\nnonpersist=%q\nnoninherited=%q\npersistent=%q\n",
		c.LocalFlags().FlagUsages(), c.InheritedFlags().FlagUsages(), c.LocalNonPersistentFlags().FlagUsages(),
		c.NonInheritedFlags().FlagUsages(), c.PersistentFlags().FlagUsages())
	fmt.Fprintf(b, "flags=%q\n", c.Flags().FlagUsages())
	for _, n := range probeFlagNames {
		f := c.Flag(n)
		fmt.Fprintf(b, "flag %s -> %v\n", n, f != nil && f.Name == n)
	}
	fmt.Fprintf(b, "groups=%d g1=%v g2=%v\n", len(c.Groups()), c.ContainsGroup("g1"), c.ContainsGroup("g2"))
	fmt.Fprintf(b, "avail=%v runnable=%v hassubs=%v hasparent=%v helpful=%v hasflags=%v hasloc=%v hasinh=%v\n",
		c.IsAvailableCommand(), c.Runnable(), c.HasSubCommands(), c.HasParent(), c.HasHelpSubCommands(),
		c.HasFlags(), c.HasLocalFlags(), c.HasInheritedFlags())
	fmt.Fprintf(b, "avail-subs=%v availflags=%v availpersist=%v availlocal=%v\n",
		c.HasAvailableSubCommands(), c.HasAvailableFlags(), c.HasAvailablePersistentFlags(), c.HasAvailableLocalFlags())
	var parents []string
	c.VisitParents(func(p *upstream.Command) { parents = append(parents, p.Name()) })
	fmt.Fprintf(b, "parents=%v root=%s\n", parents, c.Root().Name())
	fmt.Fprintf(b, "suggest=%v\n", c.SuggestionsFor("ru"))
	for _, q := range []string{"run", "ru", "RUN", "e", "nosuch", "deeply-nested-command-with-a-long-name"} {
		f, a, err := c.Find([]string{q, "x"})
		fmt.Fprintf(b, "find %s -> %v %v %v\n", q, nameOf(f), a, err)
		t, a, err := c.Traverse([]string{q, "x"})
		fmt.Fprintf(b, "traverse %s -> %v %v %v\n", q, nameOf(t), a, err)
	}
	var d strings.Builder
	c.DebugFlags()
	_ = d
	for _, s := range c.Commands() {
		udumpAPI(s, b)
	}
}

func nameOf(c interface{ Name() string }) string {
	defer func() { _ = recover() }()
	if v, ok := c.(*upstream.Command); ok && v == nil {
		return "<nil>"
	}
	if v, ok := c.(*ours.Command); ok && v == nil {
		return "<nil>"
	}
	return c.Name()
}

func odumpAPI(c *ours.Command, b *strings.Builder) {
	fmt.Fprintf(b, "== %s\n", c.CommandPath())
	fmt.Fprintf(b, "usage=%q\n", c.UsageString())
	fmt.Fprintf(b, "useline=%q name=%q display=%q\n", c.UseLine(), c.Name(), c.DisplayName())
	fmt.Fprintf(b, "pad=%d %d %d\n", c.UsagePadding(), c.CommandPathPadding(), c.NamePadding())
	fmt.Fprintf(b, "tmpl=%q %q %q\n", c.UsageTemplate(), c.HelpTemplate(), c.VersionTemplate())
	fmt.Fprintf(b, "errprefix=%q\n", c.ErrPrefix())
	fmt.Fprintf(b, "local=%q\ninherited=%q\nnonpersist=%q\nnoninherited=%q\npersistent=%q\n",
		c.LocalFlags().FlagUsages(), c.InheritedFlags().FlagUsages(), c.LocalNonPersistentFlags().FlagUsages(),
		c.NonInheritedFlags().FlagUsages(), c.PersistentFlags().FlagUsages())
	fmt.Fprintf(b, "flags=%q\n", c.Flags().FlagUsages())
	for _, n := range probeFlagNames {
		f := c.Flag(n)
		fmt.Fprintf(b, "flag %s -> %v\n", n, f != nil && f.Name == n)
	}
	fmt.Fprintf(b, "groups=%d g1=%v g2=%v\n", len(c.Groups()), c.ContainsGroup("g1"), c.ContainsGroup("g2"))
	fmt.Fprintf(b, "avail=%v runnable=%v hassubs=%v hasparent=%v helpful=%v hasflags=%v hasloc=%v hasinh=%v\n",
		c.IsAvailableCommand(), c.Runnable(), c.HasSubCommands(), c.HasParent(), c.HasHelpSubCommands(),
		c.HasFlags(), c.HasLocalFlags(), c.HasInheritedFlags())
	fmt.Fprintf(b, "avail-subs=%v availflags=%v availpersist=%v availlocal=%v\n",
		c.HasAvailableSubCommands(), c.HasAvailableFlags(), c.HasAvailablePersistentFlags(), c.HasAvailableLocalFlags())
	var parents []string
	c.VisitParents(func(p *ours.Command) { parents = append(parents, p.Name()) })
	fmt.Fprintf(b, "parents=%v root=%s\n", parents, c.Root().Name())
	fmt.Fprintf(b, "suggest=%v\n", c.SuggestionsFor("ru"))
	for _, q := range []string{"run", "ru", "RUN", "e", "nosuch", "deeply-nested-command-with-a-long-name"} {
		f, a, err := c.Find([]string{q, "x"})
		fmt.Fprintf(b, "find %s -> %v %v %v\n", q, nameOf(f), a, err)
		t, a, err := c.Traverse([]string{q, "x"})
		fmt.Fprintf(b, "traverse %s -> %v %v %v\n", q, nameOf(t), a, err)
	}
	c.DebugFlags()
	for _, s := range c.Commands() {
		odumpAPI(s, b)
	}
}

func TestCobraAPI(t *testing.T) {
	for _, sc := range cscenarios {
		if strings.Contains(sc.name, "-bad") || strings.Contains(sc.name, "usagefuncerr") {
			continue // CheckErr exits the process on a broken template
		}
		var ul, ol strings.Builder
		var ub, ob strings.Builder
		ur := ubuild(sc.tree(), &ul)
		or := obuild(sc.tree(), &ol)
		ur.SetOut(&ub)
		or.SetOut(&ob)
		udumpAPI(ur, &ub)
		odumpAPI(or, &ob)
		if ub.String() != ob.String() {
			t.Errorf("%s: API differs\n--- upstream\n%s\n--- ours\n%s", sc.name, ub.String(), ob.String())
		}
	}
}
