// Package spec holds the text the pilots share. The fwimg tree is the one of
// oracle/design5_profile_test.go (go-binfmt/fwimg cmd/fwimg at origin/main,
// 2026-12-02), whose Long and Example it repeats byte for byte.
package spec

const (
	FwimgLong = `fwimg converts an image for a target that is loaded at a fixed address from one
format to another: ELF, Intel HEX, Motorola S-record, legacy U-Boot uImage or
a raw binary in; a flat binary (like objcopy -O binary), a Motorola S-record
(objcopy -O srec), an Intel HEX file (objcopy -O ihex) or a legacy U-Boot
uImage (like mkimage) out. No binutils, no U-Boot tools.`
	FwimgExample = `  fwimg -O binary -o kernel.img kernel.elf
  fwimg info uImage`
)
