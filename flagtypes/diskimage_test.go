package flagtypes_test

import (
	"errors"

	"github.com/go-hamadryad/hamadryad/flagtypes"
)

// The union tables of the first consumer, go-diskimages/diskimage: `--size
// auto|<bytes>` and `--part <index>|<GPT name>|<UUID>`.

// Size is `--size`: Auto, or a number of bytes.
type Size struct {
	Auto  bool
	Bytes uint64
}

func parseAuto(arg string) (Size, error) {
	if arg == "auto" {
		return Size{Auto: true}, nil
	}
	return Size{}, flagtypes.Skip
}

func parseBytes(arg string) (Size, error) {
	if !allDigits(arg) {
		return Size{}, flagtypes.Skip
	}
	var n uint64
	for i := 0; i < len(arg); i++ {
		d := uint64(arg[i] - '0')
		if n > (1<<64-1-d)/10 {
			return Size{}, errors.New("out of range")
		}
		n = n*10 + d
	}
	return Size{Bytes: n}, nil
}

var sizeForms = []flagtypes.Form[Size]{
	{Name: "auto", Values: []string{"auto"}, Help: "fit the content", Parse: parseAuto},
	{Name: "bytes", Parse: parseBytes},
}

// PartRef is `--part`: a sealed interface, one type per form.
type PartRef interface{ isPartRef() }

type PartIndex int
type PartUUID [16]byte
type PartName string

func (PartIndex) isPartRef() {}
func (PartUUID) isPartRef()  {}
func (PartName) isPartRef()  {}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || '9' < s[i] {
			return false
		}
	}
	return true
}

// atoi parses decimal digits into an int31; ok is false on overflow.
func atoi(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
		if n > 1<<31-1 {
			return 0, false
		}
	}
	return n, true
}

func hexVal(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// parsePartUUID: 8-4-4-4-12 hex digits. A 36-byte argument with the dashes in
// place recognises its shape; bad digits then refuse. Anything else skips.
func parsePartUUID(arg string) (PartRef, error) {
	if len(arg) != 36 || arg[8] != '-' || arg[13] != '-' || arg[18] != '-' || arg[23] != '-' {
		return nil, flagtypes.Skip
	}
	var u PartUUID
	k := 0
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		hi, ok := hexVal(arg[i])
		if !ok {
			return nil, errors.New("not a hex digit")
		}
		if k%2 == 0 {
			u[k/2] = hi << 4
		} else {
			u[k/2] |= hi
		}
		k++
	}
	return u, nil
}

// parsePartIndex: decimal digits only; an index out of range refuses.
func parsePartIndex(arg string) (PartRef, error) {
	if !allDigits(arg) {
		return nil, flagtypes.Skip
	}
	n, ok := atoi(arg)
	if !ok {
		return nil, errors.New("index out of range")
	}
	return PartIndex(n), nil
}

// parsePartName: anything else, 1 to 36 UTF-16 code units (the GPT limit).
func parsePartName(arg string) (PartRef, error) {
	units := 0
	for _, r := range arg {
		units++
		if r >= 0x10000 {
			units++
		}
	}
	if units == 0 || units > 36 {
		return nil, errors.New("a GPT name is 1 to 36 UTF-16 units")
	}
	return PartName(arg), nil
}

var partForms = []flagtypes.Form[PartRef]{
	{Name: "uuid", Prefix: "uuid:", Parse: parsePartUUID},
	{Name: "index", Prefix: "index:", Parse: parsePartIndex},
	{Name: "name", Prefix: "name:", Parse: parsePartName, Help: "a GPT name, even one that looks like an index"},
}
