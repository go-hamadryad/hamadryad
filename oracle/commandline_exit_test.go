package oracle

// The default CommandLine is ExitOnError: a bad argument prints the usage and
// calls os.Exit(2), -h prints the usage and exits 0. That cannot be driven
// in-process, so the test binary re-executes itself as a helper that runs the
// untouched CommandLine of one implementation, and the parent compares exit
// code, stdout and stderr.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	ours "github.com/go-hamadryad/hamadryad/pflag"
	upstream "github.com/spf13/pflag"
)

const clHelperEnv = "HAMADRYAD_COMMANDLINE_HELPER"

func TestCommandLineHelperProcess(t *testing.T) {
	impl := os.Getenv(clHelperEnv)
	if impl == "" {
		t.Skip("helper for TestCommandLineExitOnError")
	}
	args := strings.Split(os.Getenv(clHelperEnv+"_ARGS"), "\x1f")
	os.Args = append([]string{"prog"}, args...)
	switch impl {
	case "upstream":
		n := upstream.String("name", "dn", "a name")
		v := upstream.BoolP("verbose", "v", false, "verbose")
		upstream.Parse()
		fmt.Printf("name=%s verbose=%v args=%q name=%q\n", *n, *v, upstream.Args(), upstream.CommandLine.Name())
	case "ours":
		n := ours.String("name", "dn", "a name")
		v := ours.BoolP("verbose", "v", false, "verbose")
		ours.Parse()
		fmt.Printf("name=%s verbose=%v args=%q name=%q\n", *n, *v, ours.Args(), ours.CommandLine.Name())
	}
	os.Exit(0)
}

func TestCommandLineExitOnError(t *testing.T) {
	type result struct {
		code           int
		stdout, stderr string
	}
	run := func(impl string, args []string) result {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCommandLineHelperProcess$")
		cmd.Env = append(os.Environ(), clHelperEnv+"="+impl, clHelperEnv+"_ARGS="+strings.Join(args, "\x1f"))
		var so, se bytes.Buffer
		cmd.Stdout, cmd.Stderr = &so, &se
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return result{code, so.String(), se.String()}
	}
	cases := [][]string{
		{},
		{"-v", "--name=x", "a", "b"},
		{"--help"},
		{"-h"},
		{"--bogus"},
		{"-z"},
		{"--name"},
		{"--", "--name"},
	}
	codes := map[int]bool{}
	for _, args := range cases {
		u, o := run("upstream", args), run("ours", args)
		if u != o {
			t.Errorf("args %q:\n upstream %+v\n ours     %+v", args, u, o)
		}
		codes[u.code] = true
		if args != nil && len(args) == 1 && args[0] == "--bogus" && !strings.Contains(u.stderr, "Usage of prog:") {
			t.Errorf("sanity: no usage on stderr: %+v", u)
		}
	}
	if !codes[0] || !codes[2] {
		t.Fatalf("exit codes seen %v, want both 0 and 2", codes)
	}
}
