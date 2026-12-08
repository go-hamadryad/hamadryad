package main

import (
	"encoding/binary"
	"testing"
)

// The byte layout handed to SetInformationJobObject, pinned on every GOOS.
func TestJobExtendedLimitInfoLayout(t *testing.T) {
	const killOnClose = 0x2000
	for _, tc := range []struct {
		name    string
		ptrSize int
		size    int
	}{
		{"64-bit", 8, 144},
		{"386", 4, 112},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := jobExtendedLimitInfo(killOnClose, tc.ptrSize)
			if len(b) != tc.size {
				t.Fatalf("size %d, want %d", len(b), tc.size)
			}
			if got := binary.LittleEndian.Uint32(b[16:]); got != killOnClose {
				t.Fatalf("LimitFlags at 16 = %#x, want %#x", got, killOnClose)
			}
			for i, v := range b {
				if (i < 16 || i >= 20) && v != 0 {
					t.Fatalf("byte %d = %#x, want 0", i, v)
				}
			}
			if got := binary.LittleEndian.Uint32(jobExtendedLimitInfo(0, tc.ptrSize)[16:]); got != 0 {
				t.Fatalf("cleared flags = %#x", got)
			}
		})
	}
}
