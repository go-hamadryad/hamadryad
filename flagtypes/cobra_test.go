package flagtypes_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-hamadryad/hamadryad/cobra"
	"github.com/go-hamadryad/hamadryad/flagtypes"
)

func execCobra(t *testing.T, cmd *cobra.Command, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out.String())
	}
	return out.String()
}

func newCobra(t *testing.T) (*cobra.Command, *FS, *[]FS, *Size, *PartRef) {
	t.Helper()
	var (
		fs    FS
		fss   []FS
		size  Size
		part  PartRef
		other string
	)
	cmd := &cobra.Command{Use: "diskimage", Run: func(*cobra.Command, []string) {}}
	cmd.Flags().StringVar(&other, "name", "x", "an ordinary flag")
	fsFlag := flagtypes.NewEnum(&fs, FSExt4, filesystems, "", 0)
	cmd.Flags().VarP(fsFlag, "filesystem", "t", "filesystem to create")
	sliceFlag := flagtypes.NewEnumSlice(&fss, nil, filesystems, "fs", 0)
	cmd.Flags().Var(sliceFlag, "fss", "filesystems")
	sizeFlag := flagtypes.NewUnion(&size, Size{Auto: true}, "auto", sizeForms, "")
	cmd.Flags().Var(sizeFlag, "size", "image size")
	partFlag := flagtypes.NewUnion[PartRef](&part, PartIndex(0), "0", partForms, "part")
	cmd.Flags().Var(partFlag, "part", "partition")
	type reg = func(string, flagtypes.Completer)
	register := func(name string, c flagtypes.Completer) {
		err := cmd.RegisterFlagCompletionFunc(name,
			flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](c))
		if err != nil {
			t.Fatal(err)
		}
	}
	register("filesystem", fsFlag)
	register("fss", sliceFlag)
	register("size", sizeFlag)
	register("part", partFlag)
	return cmd, &fs, &fss, &size, &part
}

func TestCobraHelp(t *testing.T) {
	cmd, _, _, _, _ := newCobra(t)
	got := execCobra(t, cmd, "--help")
	for _, line := range []string{
		"  -t, --filesystem ext4|xfs|vfat   filesystem to create (default ext4)\n",
		"      --fss fs                     filesystems (default [])\n",
		"      --size auto|bytes            image size (default auto)\n",
		"      --part part                  partition\n", // DefValue "0" is pflag's zero default: not shown
		"      --name string                an ordinary flag (default \"x\")\n",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("help lacks %q:\n%s", line, got)
		}
	}
}

func TestCobraParse(t *testing.T) {
	cmd, fs, fss, size, part := newCobra(t)
	execCobra(t, cmd, "-t", "fat32", "--fss=xfs,ext4", "--size", "512", "--part", "name:1")
	if *fs != FSVFAT || len(*fss) != 2 || size.Bytes != 512 || *part != PartName("1") {
		t.Fatalf("%v %v %+v %v", *fs, *fss, *size, *part)
	}
}

func TestCobraCompletion(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"__complete", "--filesystem", ""},
			"ext4\tLinux ext4\nxfs\nvfat\tFAT32, for the ESP\nfat32\tFAT32, for the ESP\n:4\n"},
		{[]string{"__complete", "--fss", "xfs,e"},
			"xfs,ext4\tLinux ext4\nxfs,vfat\tFAT32, for the ESP\nxfs,fat32\tFAT32, for the ESP\n:6\n"},
		{[]string{"__complete", "--size", ""}, "auto\tfit the content\n:4\n"},
		{[]string{"__complete", "--part", "n"},
			"uuid:\nindex:\nname:\ta GPT name, even one that looks like an index\n:6\n"},
	}
	for _, c := range cases {
		cmd, _, _, _, _ := newCobra(t)
		got := execCobra(t, cmd, c.args...)
		// The last line cobra prints is a human note on stderr; keep what precedes it.
		if i := strings.Index(got, "Completion ended"); i >= 0 {
			got = got[:i]
		}
		if got != c.want {
			t.Errorf("%v:\n%q\nwant\n%q", c.args, got, c.want)
		}
	}
}

// The directives the adapter prints are cobra's own constants.
func TestCompletionDirectivesAreCobras(t *testing.T) {
	if cobra.ShellCompDirectiveNoSpace != 2 || cobra.ShellCompDirectiveNoFileComp != 4 {
		t.Fatalf("cobra's constants moved: %d %d", cobra.ShellCompDirectiveNoSpace, cobra.ShellCompDirectiveNoFileComp)
	}
	_, d := flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](
		flagtypes.NewUnion(new(Size), Size{}, "", sizeForms, ""))(nil, nil, "")
	if d != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive = %d", d)
	}
	var fn cobra.CompletionFunc = flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](
		flagtypes.NewEnumSlice(new([]FS), nil, filesystems, "", 0))
	if _, d := fn(nil, nil, ""); d != cobra.ShellCompDirectiveNoFileComp|cobra.ShellCompDirectiveNoSpace {
		t.Fatalf("slice directive = %d", d)
	}
}
