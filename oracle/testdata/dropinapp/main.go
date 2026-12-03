// An upstream-style program: it imports github.com/spf13/cobra, pflag and
// cobra/doc and nothing of hamadryad. dropin_test.go builds this one source
// against upstream and against the drop-in modules by go.mod replace, runs both
// and compares what they print. (testdata: the go tool does not build it.)
package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
	"github.com/spf13/pflag"
)

var pkgLevel = pflag.String("pkglevel", "dflt", "a flag on pflag.CommandLine")

func rootCmd() *cobra.Command {
	var verbose bool
	var cfg string
	root := &cobra.Command{
		Use:          "app",
		Short:        "an upstream-style program",
		Long:         "app exercises cobra, pflag and cobra/doc.\nSecond line.",
		Version:      "1.2.3",
		SilenceUsage: false,
		Example:      "  app serve --port 80",
	}
	root.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "talk more")
	root.PersistentFlags().StringVar(&cfg, "config", "app.yaml", "config file")
	addBridge(root.PersistentFlags())

	var (
		port    int
		addr    net.IP
		cidr    net.IPNet
		tags    []string
		timeout time.Duration
		level   int
		ratio   float64
		hexv    []byte
		when    time.Time
		name    string
	)
	serve := &cobra.Command{
		Use:     "serve [flags] [target]",
		Aliases: []string{"run"},
		Short:   "start serving",
		Args:    cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return []string{"alpha\tfirst", "beta\tsecond"}, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintf(cmd.OutOrStdout(), "serve port=%d addr=%v cidr=%v tags=%v timeout=%v level=%d ratio=%g hex=%x when=%s name=%q verbose=%v cfg=%s pkglevel=%s args=%v\n",
				port, addr, cidr.String(), tags, timeout, level, ratio, hexv, when.Format(time.RFC3339), name, verbose, cfg, *pkgLevel, args)
			return nil
		},
	}
	f := serve.Flags()
	f.IntVarP(&port, "port", "p", 8080, "port to listen on")
	f.IPVar(&addr, "addr", net.ParseIP("127.0.0.1"), "address")
	f.IPNetVar(&cidr, "net", net.IPNet{}, "network")
	f.StringSliceVar(&tags, "tags", []string{"a"}, "tags")
	f.DurationVar(&timeout, "timeout", 3*time.Second, "timeout")
	f.CountVarP(&level, "level", "l", "level")
	f.Float64Var(&ratio, "ratio", 0.5, "ratio")
	f.BytesHexVar(&hexv, "hex", nil, "hex bytes")
	f.TimeVar(&when, "when", time.Time{}, []string{time.RFC3339}, "when")
	f.StringVar(&name, "name", "", "name")
	f.String("old", "", "an old flag")
	_ = f.MarkDeprecated("old", "use --name")
	f.String("secret", "", "hidden flag")
	_ = f.MarkHidden("secret")
	_ = serve.MarkFlagRequired("name")
	_ = serve.RegisterFlagCompletionFunc("name", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return []string{"x", "y"}, cobra.ShellCompDirectiveNoFileComp
	})
	f.Bool("a", false, "group a")
	f.Bool("b", false, "group b")
	serve.MarkFlagsMutuallyExclusive("a", "b")

	echo := &cobra.Command{
		Use:   "echo words...",
		Short: "print the arguments",
		Args:  cobra.MinimumNArgs(1),
		Run:   func(cmd *cobra.Command, args []string) { fmt.Fprintln(cmd.OutOrStdout(), args) },
	}
	fail := &cobra.Command{
		Use:   "fail",
		Short: "always fails",
		RunE:  func(*cobra.Command, []string) error { return errors.New("boom") },
	}
	root.AddCommand(serve, echo, fail)
	return root
}

func main() {
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	root := rootCmd()
	runtime.ReadMemStats(&m1)
	if os.Getenv("DROPIN_ALLOCS") != "" {
		fmt.Fprintf(os.Stderr, "ALLOCS init=%d build=%d\n", m0.Mallocs, m1.Mallocs-m0.Mallocs)
		return
	}
	if len(os.Args) > 2 && os.Args[1] == "docs" {
		root.DisableAutoGenTag = true
		var err error
		switch os.Args[2] {
		case "md":
			err = doc.GenMarkdown(root.Commands()[0], os.Stdout)
		case "man":
			err = doc.GenMan(root.Commands()[0], &doc.GenManHeader{Title: "APP", Section: "1", Source: "app", Manual: "app manual"}, os.Stdout)
		case "yaml":
			err = doc.GenYaml(root.Commands()[0], os.Stdout)
		case "rest":
			err = doc.GenReST(root.Commands()[0], os.Stdout)
		default:
			err = errors.New("unknown docs kind")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
