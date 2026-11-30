package oracle

// Per-command customisations, applied by name to both packages so that the
// template, usage and help function chains (which walk to the parents) and
// the global normalisation function are exercised with inheritance.

import (
	"errors"
	"fmt"
	"strings"

	ours "github.com/go-hamadryad/hamadryad/cobra"
	oflag "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/cobra"
	uflag "github.com/spf13/pflag"
)

func uapplyCustoms(c *upstream.Command, custom []string) {
	for _, name := range custom {
		switch name {
		case "errprefix":
			c.SetErrPrefix("Oops:")
		case "usagetmpl":
			c.SetUsageTemplate("USAGE {{.CommandPath}} {{.UseLine}}\n")
		case "helptmpl":
			c.SetHelpTemplate("HELP {{.Name}}\n")
		case "versiontmpl":
			c.SetVersionTemplate("ver={{.Version}}\n")
		case "badusagetmpl":
			c.SetUsageTemplate("{{.Nope}}")
		case "badhelptmpl":
			c.SetHelpTemplate("{{.Nope}}")
		case "badversiontmpl":
			c.SetVersionTemplate("{{.Nope}}")
		case "emptyusagetmpl":
			c.SetUsageTemplate("")
		case "emptyhelptmpl":
			c.SetHelpTemplate("")
		case "emptyversiontmpl":
			c.SetVersionTemplate("")
		case "usagefunc":
			c.SetUsageFunc(func(cmd *upstream.Command) error {
				_, err := fmt.Fprintf(cmd.OutOrStderr(), "usagefunc(%s)\n", cmd.CommandPath())
				return err
			})
		case "usagefuncerr":
			c.SetUsageFunc(func(cmd *upstream.Command) error {
				return errors.New("usage func failed for " + cmd.Name())
			})
		case "helpfunc":
			c.SetHelpFunc(func(cmd *upstream.Command, args []string) {
				fmt.Fprintf(cmd.OutOrStdout(), "helpfunc(%s %v) ctx=%v\n", cmd.CommandPath(), args, cmd.Context() != nil)
			})
		case "helpcmd":
			c.SetHelpCommand(&upstream.Command{Use: "help [topic]", Short: "custom help", Run: func(cmd *upstream.Command, args []string) {
				fmt.Fprintf(cmd.OutOrStdout(), "custom help %v\n", args)
			}})
		case "helpgroup":
			c.AddGroup(&upstream.Group{ID: "g1", Title: "Group one:"})
			c.SetHelpCommandGroupID("g1")
		case "completiongroup":
			c.AddGroup(&upstream.Group{ID: "g1", Title: "Group one:"})
			c.SetCompletionCommandGroupID("g1")
		case "setin":
			c.SetIn(strings.NewReader("piped input"))
		case "globnorm":
			c.SetGlobalNormalizationFunc(func(_ *uflag.FlagSet, n string) uflag.NormalizedName {
				return uflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
			})
		}
	}
}

func oapplyCustoms(c *ours.Command, custom []string) {
	for _, name := range custom {
		switch name {
		case "errprefix":
			c.SetErrPrefix("Oops:")
		case "usagetmpl":
			c.SetUsageTemplate("USAGE {{.CommandPath}} {{.UseLine}}\n")
		case "helptmpl":
			c.SetHelpTemplate("HELP {{.Name}}\n")
		case "versiontmpl":
			c.SetVersionTemplate("ver={{.Version}}\n")
		case "badusagetmpl":
			c.SetUsageTemplate("{{.Nope}}")
		case "badhelptmpl":
			c.SetHelpTemplate("{{.Nope}}")
		case "badversiontmpl":
			c.SetVersionTemplate("{{.Nope}}")
		case "emptyusagetmpl":
			c.SetUsageTemplate("")
		case "emptyhelptmpl":
			c.SetHelpTemplate("")
		case "emptyversiontmpl":
			c.SetVersionTemplate("")
		case "usagefunc":
			c.SetUsageFunc(func(cmd *ours.Command) error {
				_, err := fmt.Fprintf(cmd.OutOrStderr(), "usagefunc(%s)\n", cmd.CommandPath())
				return err
			})
		case "usagefuncerr":
			c.SetUsageFunc(func(cmd *ours.Command) error {
				return errors.New("usage func failed for " + cmd.Name())
			})
		case "helpfunc":
			c.SetHelpFunc(func(cmd *ours.Command, args []string) {
				fmt.Fprintf(cmd.OutOrStdout(), "helpfunc(%s %v) ctx=%v\n", cmd.CommandPath(), args, cmd.Context() != nil)
			})
		case "helpcmd":
			c.SetHelpCommand(&ours.Command{Use: "help [topic]", Short: "custom help", Run: func(cmd *ours.Command, args []string) {
				fmt.Fprintf(cmd.OutOrStdout(), "custom help %v\n", args)
			}})
		case "helpgroup":
			c.AddGroup(&ours.Group{ID: "g1", Title: "Group one:"})
			c.SetHelpCommandGroupID("g1")
		case "completiongroup":
			c.AddGroup(&ours.Group{ID: "g1", Title: "Group one:"})
			c.SetCompletionCommandGroupID("g1")
		case "setin":
			c.SetIn(strings.NewReader("piped input"))
		case "globnorm":
			c.SetGlobalNormalizationFunc(func(_ *oflag.FlagSet, n string) oflag.NormalizedName {
				return oflag.NormalizedName(strings.ReplaceAll(n, "_", "-"))
			})
		}
	}
}
