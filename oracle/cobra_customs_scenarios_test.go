package oracle

// Scenarios that apply the customisations of cobra_customs_test.go, plus the
// E-form hooks that succeed or fail after the run, a Version root without a
// -v flag, and long names that widen the usage columns.

func customTree(custom ...string) func() *cspec {
	return func() *cspec {
		return &cspec{
			use: "app", short: "the app", long: "the long app", version: "1.2.3", custom: custom,
			pflags: []cflag{boo("verbose", "")},
			subs: cmds(
				&cspec{use: "run", short: "run it", hooks: "R", flags: []cflag{str("out", "o")}, args: "exact1"},
				&cspec{use: "deeply-nested-command-with-a-long-name", short: "long", hooks: "R", subs: cmds(
					&cspec{use: "leaf", short: "leaf", hooks: "R", custom: []string{"usagefunc"}},
					&cspec{use: "leaf2", short: "leaf2", hooks: "R", custom: custom},
				)},
				&cspec{use: "topic", short: "a help topic with no run"},
				&cspec{use: "ver", short: "versioned sub", version: "3.0", hooks: "R"},
				&cspec{use: "old", short: "old", deprecated: "use run", hooks: "R"},
				&cspec{use: "e", short: "e", efunc: "poOP", hooks: "R", runE: true},
				&cspec{use: "fo", short: "fo", fail: "o", hooks: "R"},
				&cspec{use: "fO", short: "fO", fail: "O", hooks: "R"},
				&cspec{use: "fP", short: "fP", fail: "P", hooks: "R"},
				&cspec{use: "fp", short: "fp", fail: "p", hooks: "R"},
				&cspec{use: "fR", short: "fR", fail: "R"},
				&cspec{use: "norm", short: "norm", hooks: "R", flags: []cflag{str("some-flag", "")}, custom: []string{"globnorm"}},
			),
		}
	}
}

func init() {
	args := [][]string{
		argv(), argv("--help"), argv("-h"), argv("help"), argv("help", "run"), argv("help", "topic"),
		argv("help", "nosuch"), argv("help", "deeply-nested-command-with-a-long-name", "leaf"),
		argv("--version"), argv("-v"), argv("version"), argv("run"), argv("run", "--bad"), argv("run", "a", "b"),
		argv("nosuch"), argv("deeply-nested-command-with-a-long-name", "leaf", "--bad"),
		argv("deeply-nested-command-with-a-long-name", "leaf2", "--bad"),
		argv("deeply-nested-command-with-a-long-name", "leaf2", "--help"),
		argv("deeply-nested-command-with-a-long-name", "--help"),
		argv("deeply-nested-command-with-a-long-name", "leaf2", "--version"),
		argv("ver", "--version"), argv("ver", "--help"), argv("ver"),
		argv("e"), argv("fo"), argv("fO"), argv("fP"), argv("fp"), argv("fR"), argv("old"),
		argv("norm", "--some_flag", "x"), argv("norm", "--some-flag", "x"),
		argv("__complete", ""), argv("__complete", "help", ""), argv("__complete", "help", "ru"),
		argv("__complete", "help", "deeply-nested-command-with-a-long-name", ""),
		argv("__complete", "run", "--"), argv("completion", "bash"), argv("completion", "nosuch"),
		argv("run", "--help"), argv("run", "-h"), argv("run", "--version"), argv("old", "--help"),
		argv("deeply-nested-command-with-a-long-name", "leaf", "--help"),
		argv("deeply-nested-command-with-a-long-name", "leaf", "--version"),
		argv("deeply-nested-command-with-a-long-name", "leaf", "-h"),
		argv("deeply-nested-command-with-a-long-name"), argv("topic", "--help"), argv("topic"),
		argv("e", "x"), argv("fo", "x"), argv("nosuch", "--help"), argv("help", "help"),
		argv("__complete", "run", ""), argv("__complete", "e", ""), argv("__complete", "", ""),
		argv("__completeNoDesc", "help", ""), argv("__complete", "help", "t"), argv("__complete", "he"),
		argv("__complete", "help", "deeply-nested-command-with-a-long-name", "l"),
		argv("--verbose", "run", "x"), argv("run", "x", "--verbose"), argv("--bad", "run"),
	}
	for _, c := range [][]string{
		nil, {"errprefix"}, {"usagetmpl"}, {"helptmpl"}, {"versiontmpl"},
		{"badhelptmpl"}, {"badversiontmpl"},
		{"emptyusagetmpl"}, {"emptyhelptmpl"}, {"emptyversiontmpl"},
		{"usagefunc"}, {"helpfunc"}, {"helpcmd"}, {"helpgroup"}, {"completiongroup"},
		{"helpcmd", "helpgroup"}, {"helpgroup", "helpcmd"},
		{"usagetmpl", "helptmpl", "versiontmpl", "errprefix"},
	} {
		name := "custom"
		for _, n := range c {
			name += "-" + n
		}
		cscenarios = append(cscenarios, struct {
			name string
			tree func() *cspec
			argv [][]string
		}{name, customTree(c...), args})
	}
	cscenarios = append(cscenarios, struct {
		name string
		tree func() *cspec
		argv [][]string
	}{"versionnoshort", func() *cspec {
		return &cspec{use: "app", version: "9", hooks: "R", flags: []cflag{boo("verbose", "v")}}
	}, [][]string{argv("--version"), argv("-v"), argv("--help")}})
}
