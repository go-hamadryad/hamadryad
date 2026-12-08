package main

import "encoding/binary"

// jobLimitFlagsOffset is the offset of
// JOBOBJECT_EXTENDED_LIMIT_INFORMATION.BasicLimitInformation.LimitFlags: after
// the two LARGE_INTEGER fields (PerProcessUserTimeLimit, PerJobUserTimeLimit),
// 16 bytes on 32 and 64 bits alike (MS Learn, JOBOBJECT_BASIC_LIMIT_INFORMATION).
const jobLimitFlagsOffset = 16

// jobExtendedLimitInfo returns a zeroed JOBOBJECT_EXTENDED_LIMIT_INFORMATION
// with LimitFlags set, for a pointer of ptrSize bytes. The structure is built as
// bytes because its layout differs between 32 and 64 bits (the 8-byte
// LARGE_INTEGER fields are 8-aligned in C, not in Go on 386): 144 bytes on
// 64-bit, 112 on 32-bit. It is portable code so that the layout is tested on
// every platform, not only where the structure is used.
func jobExtendedLimitInfo(flags uint32, ptrSize int) []byte {
	size := 144
	if ptrSize == 4 {
		size = 112
	}
	buf := make([]byte, size)
	binary.LittleEndian.PutUint32(buf[jobLimitFlagsOffset:], flags)
	return buf
}
