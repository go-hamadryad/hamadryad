package oracle

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	hcobra "github.com/go-hamadryad/hamadryad/cobra"
	"github.com/go-hamadryad/hamadryad/flagtypes"
	hpflag "github.com/go-hamadryad/hamadryad/pflag"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type fsT int

const (
	fsExt4 fsT = iota + 1
	fsXFS
	fsVFAT
)

var fsChoices = []flagtypes.Choice[fsT]{
	{Value: fsExt4, Names: []string{"ext4"}, Help: "Linux ext4"},
	{Value: fsXFS, Names: []string{"xfs"}},
	{Value: fsVFAT, Names: []string{"vfat", "fat32"}, Help: "FAT32, for the ESP"},
}

// Both flag sets get the SAME values; parse results, errors and help must be
// byte-equal between upstream spf13/pflag v1.1.0 and hamadryad's pflag.
func TestUpstreamAndOursAgree(t *testing.T) {
	var (
		uv, hv       fsT
		us, hs       []fsT
		uPart, hPart ifacePart
	)
	up := pflag.NewFlagSet("t", pflag.ContinueOnError)
	up.VarP(flagtypes.NewEnum(&uv, fsExt4, fsChoices, "", 0), "filesystem", "t", "filesystem")
	up.Var(flagtypes.NewEnumSlice(&us, nil, fsChoices, "", flagtypes.FoldCase), "fss", "filesystems")
	up.Var(flagtypes.NewUnion[ifacePart](&uPart, partIndex(0), partForms, "", "0"), "part", "partition")
	up.Lookup("filesystem").NoOptDefVal = "xfs"
	ho := hpflag.NewFlagSet("t", hpflag.ContinueOnError)
	ho.VarP(flagtypes.NewEnum(&hv, fsExt4, fsChoices, "", 0), "filesystem", "t", "filesystem")
	ho.Var(flagtypes.NewEnumSlice(&hs, nil, fsChoices, "", flagtypes.FoldCase), "fss", "filesystems")
	ho.Var(flagtypes.NewUnion[ifacePart](&hPart, partIndex(0), partForms, "", "0"), "part", "partition")
	ho.Lookup("filesystem").NoOptDefVal = "xfs"

	if u, h := up.FlagUsages(), ho.FlagUsages(); u != h {
		t.Fatalf("help differs:\nupstream %q\nours     %q", u, h)
	}
	for _, args := range [][]string{
		{"-t", "vfat"}, {"--filesystem"}, {"-t=fat32", "--fss=XFS,ext4", "--fss", "FAT32"},
		{"--part=3"}, {"--part=name:3"}, {"--part=rootfs"}, {"--part=99999999999999999999"},
		{"-t=btrfs"}, {"--fss=xfs,ntfs"}, {"--fss="},
		// no NoOptDefVal on the value: "fat32" is a positional, not the value of -t
		{"-t", "fat32", "pos"}, {"--part=uuid:ESP"}, {"--part=index:abc"},
	} {
		ue, he := up.Parse(args), ho.Parse(args)
		if (ue == nil) != (he == nil) || (ue != nil && ue.Error() != he.Error()) {
			t.Errorf("%v: upstream %v, ours %v", args, ue, he)
		}
		if ue != nil {
			var ce *flagtypes.ChoiceError
			var fe *flagtypes.FormError
			if !errors.As(ue, &ce) && !errors.As(ue, &fe) {
				t.Errorf("%v: upstream's Unwrap does not reach the cause: %v", args, ue)
			}
		}
		if uv != hv || !slices.Equal(us, hs) || uPart != hPart ||
			!slices.Equal(up.Args(), ho.Args()) {
			t.Errorf("%v: values differ: %v %v / %v %v / %v %v", args, uv, hv, us, hs, uPart, hPart)
		}
	}
}

func TestDirectiveConstantsMatchBothCobras(t *testing.T) {
	if int(cobra.ShellCompDirectiveNoSpace) != 2 || int(cobra.ShellCompDirectiveNoFileComp) != 4 {
		t.Fatalf("upstream constants moved: %d %d", cobra.ShellCompDirectiveNoSpace, cobra.ShellCompDirectiveNoFileComp)
	}
	if int(hcobra.ShellCompDirectiveNoSpace) != 2 || int(hcobra.ShellCompDirectiveNoFileComp) != 4 {
		t.Fatalf("hamadryad constants moved")
	}
	var v fsT
	e := flagtypes.NewEnum(&v, fsExt4, fsChoices, "", 0)
	// The adapter's type is exactly each cobra's CompletionFunc (compile-time).
	var _ cobra.CompletionFunc = flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](e)
	var _ hcobra.CompletionFunc = flagtypes.Completion[*hcobra.Command, hcobra.ShellCompDirective](e)
}

func runComplete(t *testing.T, execute func(args []string) string, args ...string) string {
	t.Helper()
	return execute(append([]string{"__complete"}, args...))
}

// `__complete` through both cobras prints the same bytes for the same values.
func TestCompleteThroughBothCobras(t *testing.T) {
	var uv, hv fsT
	var us, hs []fsT
	var uPart, hPart ifacePart
	uc := &cobra.Command{Use: "d", Run: func(*cobra.Command, []string) {}}
	hc := &hcobra.Command{Use: "d", Run: func(*hcobra.Command, []string) {}}
	ue := flagtypes.NewEnum(&uv, fsExt4, fsChoices, "", 0)
	he := flagtypes.NewEnum(&hv, fsExt4, fsChoices, "", 0)
	uls := flagtypes.NewEnumSlice(&us, nil, fsChoices, "", 0)
	hls := flagtypes.NewEnumSlice(&hs, nil, fsChoices, "", 0)
	uu := flagtypes.NewUnion[ifacePart](&uPart, partIndex(0), partForms, "", "0")
	hu := flagtypes.NewUnion[ifacePart](&hPart, partIndex(0), partForms, "", "0")
	uc.Flags().Var(ue, "fs", "")
	hc.Flags().Var(he, "fs", "")
	uc.Flags().Var(uls, "fss", "")
	hc.Flags().Var(hls, "fss", "")
	uc.Flags().Var(uu, "part", "")
	hc.Flags().Var(hu, "part", "")
	for _, r := range []struct {
		name string
		u, h flagtypes.Completer
	}{{"fs", ue, he}, {"fss", uls, hls}, {"part", uu, hu}} {
		if err := uc.RegisterFlagCompletionFunc(r.name, flagtypes.Completion[*cobra.Command, cobra.ShellCompDirective](r.u)); err != nil {
			t.Fatal(err)
		}
		if err := hc.RegisterFlagCompletionFunc(r.name, flagtypes.Completion[*hcobra.Command, hcobra.ShellCompDirective](r.h)); err != nil {
			t.Fatal(err)
		}
	}
	runU := func(args []string) string {
		var b bytes.Buffer
		uc.SetOut(&b)
		uc.SetErr(&b)
		uc.SetArgs(args)
		if err := uc.Execute(); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	runH := func(args []string) string {
		var b bytes.Buffer
		hc.SetOut(&b)
		hc.SetErr(&b)
		hc.SetArgs(args)
		if err := hc.Execute(); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	for _, args := range [][]string{
		{"--fs", ""}, {"--fss", ""}, {"--fss", "xfs,e"}, {"--fss", "xfs"}, {"--part", ""}, {"--part", "na"},
		{"--fss", "ext4"}, // a slice flag stays proposed after use (SliceValue)
	} {
		u, h := runComplete(t, runU, args...), runComplete(t, runH, args...)
		if u != h {
			t.Errorf("%v:\nupstream %q\nours     %q", args, u, h)
		}
		if !strings.Contains(u, "\n:") {
			t.Errorf("%v: no directive line in %q", args, u)
		}
	}
	// SliceValue: after --fss was given, cobra still proposes it (both cobras).
	for name, got := range map[string]string{
		"upstream": runU([]string{"__complete", "--fss", "xfs", "--"}),
		"ours":     runH([]string{"__complete", "--fss", "xfs", "--"}),
	} {
		if !strings.Contains(got, "--fss") {
			t.Errorf("%s cobra stopped proposing --fss after use: %q", name, got)
		}
	}
}
