package flagtypes_test

import (
	"fmt"

	"github.com/go-hamadryad/hamadryad/flagtypes"
	"github.com/go-hamadryad/hamadryad/pflag"
)

// `--filesystem` as an enum, with an alias.
func ExampleEnum() {
	var fs FS
	fl := pflag.NewFlagSet("diskimage", pflag.ContinueOnError)
	fl.VarP(flagtypes.NewEnum(&fs, FSExt4, filesystems, "", 0), "filesystem", "t", "filesystem to create")
	fmt.Print(fl.FlagUsages())
	fmt.Println(fl.Parse([]string{"-t=fat32"}), fs == FSVFAT)
	err := fl.Parse([]string{"-t=ntfs"})
	fmt.Println(err)
	// Output:
	//   -t, --filesystem ext4|xfs|vfat   filesystem to create (default ext4)
	// <nil> true
	// invalid argument "ntfs" for "-t, --filesystem" flag: must be one of ext4, xfs, vfat/fat32
}

// `--size auto|<bytes>`.
func ExampleUnion_size() {
	var size Size
	fl := pflag.NewFlagSet("diskimage", pflag.ContinueOnError)
	u := flagtypes.NewUnion(&size, Size{Auto: true}, "auto", sizeForms, "")
	fl.Var(u, "size", "image size")
	fmt.Print(fl.FlagUsages())
	fmt.Println(fl.Parse([]string{"--size=auto"}), size.Auto, u.Form().Name)
	fmt.Println(fl.Parse([]string{"--size=1048576"}), size.Bytes, u.Form().Name)
	fmt.Println(fl.Parse([]string{"--size=big"}))
	fmt.Println(fl.Parse([]string{"--size=99999999999999999999"}))
	// Output:
	//       --size auto|bytes   image size (default auto)
	// <nil> true auto
	// <nil> 1048576 bytes
	// invalid argument "big" for "--size" flag: must be one of auto, bytes
	// invalid argument "99999999999999999999" for "--size" flag: bytes: out of range
}

// `--part <index>|<GPT name>|<UUID>`: the order is the policy (a bare digit
// string is an index), and `name:` forces a GPT name that looks like an index.
func ExampleUnion_part() {
	var part PartRef
	fl := pflag.NewFlagSet("diskimage", pflag.ContinueOnError)
	u := flagtypes.NewUnion[PartRef](&part, PartIndex(0), "0", partForms, "")
	fl.Var(u, "part", "partition")
	for _, arg := range []string{
		"2",                                    // an index
		"rootfs",                               // a GPT name
		"0fc63daf-8483-4772-8e79-3d69d8477de4", // a UUID
		"1",                                    // a GPT name "1" reads as the index 1 ...
		"name:1",                               // ... unless it is forced
		"99999999999999999999",                 // refused: never a name
	} {
		if err := fl.Parse([]string{"--part=" + arg}); err != nil {
			fmt.Println(err)
			continue
		}
		fmt.Printf("%-40s %-6s %v\n", arg, u.Form().Name, part)
	}
	// Output:
	// 2                                        index  2
	// rootfs                                   name   rootfs
	// 0fc63daf-8483-4772-8e79-3d69d8477de4     uuid   [15 198 61 175 132 131 71 114 142 121 61 105 216 71 125 228]
	// 1                                        index  1
	// name:1                                   name   1
	// invalid argument "99999999999999999999" for "--part" flag: index: index out of range
}
