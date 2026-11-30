package oracle

// More scenario groups, each added because it reaches a branch of the port
// that the first groups left unreached: traversal with persistent flags at
// several levels, help and version flags that are not booleans, SuggestFor,
// hook chains, stdin, deprecated and hidden flags, and odd Use strings.

type scn = struct {
	name string
	tree func() *cspec
	argv [][]string
}

func traverseTree() *cspec {
	return &cspec{
		use: "root", traverse: true, hooks: "PpRoO", short: "root",
		pflags: []cflag{str("name", "n"), boo("verbose", "v"), cnt("level", "l")},
		flags:  []cflag{str("rootonly", "r"), boo("quiet", "q")},
		subs: cmds(
			&cspec{use: "mid", traverse: true, hooks: "PpRoO", short: "mid", flags: []cflag{str("midlocal", "m")},
				pflags: []cflag{str("midp", "p")},
				subs: cmds(
					&cspec{use: "leaf", hooks: "R", short: "leaf", flags: []cflag{num("count", "c")}, args: "arbitrary"},
					&cspec{use: "other", hooks: "R", short: "other", args: "none"},
				)},
			&cspec{use: "plain", hooks: "R", short: "plain", args: "arbitrary"},
		),
	}
}

func hookChain() *cspec {
	return &cspec{
		use: "chain", hooks: "PpRoO", short: "chain",
		subs: cmds(
			&cspec{use: "a", hooks: "PpRoO", short: "a", subs: cmds(
				&cspec{use: "b", hooks: "pRo", short: "b"},
				&cspec{use: "c", hooks: "R", efunc: "PO", short: "c"},
				&cspec{use: "d", hooks: "R", fail: "O", efunc: "P", short: "d"},
			)},
			&cspec{use: "e", efunc: "PpRoO", short: "e"},
			&cspec{use: "f", fail: "PRO", short: "f"},
		),
	}
}

func init() {
	add := func(name string, tree func() *cspec, av ...[]string) {
		cscenarios = append(cscenarios, scn{name, tree, av})
	}

	add("traverse2", traverseTree,
		argv("--name", "x", "mid", "--midlocal", "y", "leaf", "-c", "3", "arg"),
		argv("-v", "mid", "-p", "q", "other"), argv("--rootonly", "a", "mid", "leaf"),
		argv("mid", "--rootonly", "a", "leaf"), argv("--rootonly", "a", "plain", "x"),
		argv("--name", "plain"), argv("-vq", "plain", "x"), argv("--nosuch", "plain"),
		argv("mid", "--nosuch", "leaf"), argv("mid", "other", "x"), argv("--level", "mid"),
		argv("-l", "-l", "mid", "leaf"), argv("--name=a", "mid", "--name=b", "leaf"),
		argv("-n", "x", "-r", "y", "mid", "leaf"), argv("--", "mid"), argv("mid", "--", "leaf"),
		argv("mid", "-m"), argv("--name", "x", "--", "mid"), argv("mid", "leaf", "--help"),
		argv("--help", "mid"), argv("help", "mid", "leaf"), argv("mid", "nosuch"), argv("-q", "-q"),
		argv("--rootonly"), argv("-r"), argv("mid", "-p"), argv("-n"), argv("--name", "--verbose", "plain"))

	add("hookchain", hookChain,
		argv("a", "b"), argv("a", "c"), argv("a", "d"), argv("a"), argv("e"), argv("f"), argv("a", "b", "x"))

	// help and version flags that are strings: the default ones are not added.
	add("nonboolhelp", func() *cspec {
		return &cspec{use: "app", version: "1", hooks: "R", short: "app",
			flags: []cflag{str("help", "h"), str("version", "v")},
			subs:  cmds(&cspec{use: "sub", hooks: "R", short: "sub", flags: []cflag{str("help", "")}})}
	}, argv("--help", "x"), argv("-h", "x"), argv("--version", "y"), argv("-v", "y"), argv("--help"), argv("sub", "--help", "x"),
		argv("sub", "-h"), argv("sub", "--version"), argv("help"), argv("help", "sub"))

	// A boolean --help declared by the application itself.
	add("boolhelp", func() *cspec {
		return &cspec{use: "app", hooks: "R", short: "app", flags: []cflag{boo("help", "")}}
	}, argv("--help"), argv(), argv("--help=false"))

	add("suggestfor", func() *cspec {
		return &cspec{use: "app", short: "app", hooks: "R", subs: cmds(
			&cspec{use: "delete", short: "delete", hooks: "R", suggestFor: []string{"remove", "Erase"}},
			&cspec{use: "list", short: "list", hooks: "R", aliases: []string{"ls"}, suggestFor: []string{"show"}},
			&cspec{use: "hidden", short: "hidden", hidden: true, hooks: "R", suggestFor: []string{"secret"}},
			&cspec{use: "gone", short: "gone", deprecated: "no", hooks: "R", suggestFor: []string{"away"}},
		)}
	}, argv("remove"), argv("Remove"), argv("REMOVE"), argv("erase"), argv("Erase"), argv("show"), argv("secret"),
		argv("away"), argv("lst"), argv("delet"), argv("dlete"), argv("liist"), argv("LIST"), argv("x"), argv("remove", "x"))

	// Standard input given with SetIn is found from a sub command.
	add("stdin", func() *cspec {
		return &cspec{use: "app", custom: []string{"setin"}, short: "app",
			subs: cmds(&cspec{use: "cat", hooks: "R", readIn: true, short: "cat"},
				&cspec{use: "own", hooks: "R", readIn: true, short: "own", custom: []string{"setin"}})}
	}, argv("cat"), argv("own"))

	add("deprecatedflags", func() *cspec {
		return &cspec{use: "app", hooks: "R", short: "app",
			flags: []cflag{
				{kind: "string", name: "old", deprecated: "use --new"},
				{kind: "bool", name: "ghost", hidden: true},
				{kind: "int", name: "num", def: "3", short: "n"},
				{kind: "string", name: "both", deprecated: "gone", hidden: true},
			}}
	}, argv("--old", "x"), argv("--ghost"), argv("--help"), argv("--both", "1"), argv("-n", "4"), argv("--num"))

	// Names and Use strings that widen or break the usage columns.
	add("usestrings", func() *cspec {
		return &cspec{use: "", short: "empty use", hooks: "R", subs: cmds(
			&cspec{use: "a-very-very-very-long-command-name-indeed [flags]", short: "long", hooks: "R"},
			&cspec{use: "b", short: "short", hooks: "R", aliases: []string{"bb"}},
			&cspec{use: "c\tTAB", short: "tab", hooks: "R"},
		)}
	}, argv(), argv("--help"), argv("help"), argv("b"), argv("bb"), argv("zz"), argv("a-very-very-very-long-command-name-indeed"))

	add("emptyroot", func() *cspec { return &cspec{} }, argv(), argv("--help"), argv("x"), argv("help"))
	add("emptyrootsub", func() *cspec {
		return &cspec{subs: cmds(&cspec{use: "s", hooks: "R"})}
	}, argv(), argv("--help"), argv("s"), argv("x"))

	add("displayname", func() *cspec {
		return &cspec{use: "app", short: "app", hooks: "R", displayName: "my-app", subs: cmds(
			&cspec{use: "sub", hooks: "R", short: "sub", displayName: "my-sub", flags: []cflag{str("f", "")}, args: "none"},
			&cspec{use: "other", hooks: "R", short: "other"},
		)}
	}, argv("--help"), argv("sub", "--help"), argv("sub", "x"), argv("sub", "--bad"), argv("other", "--help"), argv("help", "sub"), argv("nosuch"), argv("--version"))

	add("noflagparsereq", func() *cspec {
		return &cspec{use: "app", short: "app", hooks: "R", noFlagParse: true, flags: []cflag{req(str("must", ""))}}
	}, argv(), argv("--must", "x"), argv("--help"), argv("-h"), argv("a", "--b"))

	add("requiredpersistent", func() *cspec {
		return &cspec{use: "app", short: "app", pflags: []cflag{req(str("pm", ""))}, subs: cmds(
			&cspec{use: "s", hooks: "R", short: "s"}, &cspec{use: "t", hooks: "R", short: "t", flags: []cflag{req(str("tm", ""))}})}
	}, argv("s"), argv("s", "--pm", "1"), argv("t", "--pm", "1"), argv("t", "--tm", "1"), argv("t", "--pm", "1", "--tm", "1"), argv("--help"), argv("t", "--help"))

	add("localflagsparent", func() *cspec {
		return &cspec{use: "app", short: "app", hooks: "R", flags: []cflag{str("local", "l")}, pflags: []cflag{str("pers", "p")},
			subs: cmds(&cspec{use: "s", hooks: "R", short: "s", flags: []cflag{str("sl", "")}})}
	}, argv("s", "--local", "x"), argv("--local", "x", "s"), argv("s", "--pers", "x"), argv("s", "-l", "x"), argv("s", "-p", "x"), argv("s", "--help"))
}
