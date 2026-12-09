// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"fmt"
	"math"
)

const (
	headerSize = 564

	// Offsets in the Unicode header (MS-PST 2.2.2.6).
	offVer      = 10
	offRootNBT  = 216
	offRootBBT  = 232
	offCrypt    = 513
	cryptNone   = 0
	cryptPermut = 1
	cryptCyclic = 2
)

// bref is a block reference: an id and the absolute file offset.
type bref struct {
	bid uint64
	ib  int64
}

type header struct {
	crypt    byte
	nbt, bbt bref
}

func le16(b []byte) int      { return int(binary.LittleEndian.Uint16(b)) }
func leU16(b []byte) uint16  { return binary.LittleEndian.Uint16(b) }
func le32(b []byte) uint32   { return binary.LittleEndian.Uint32(b) }
func le64(b []byte) uint64   { return binary.LittleEndian.Uint64(b) }
func leInt64(b []byte) int64 { return int64(binary.LittleEndian.Uint64(b) & math.MaxInt64) }

func parseHeader(b []byte, size int64) (header, error) {
	if len(b) < 4 || string(b[:4]) != "!BDN" {
		return header{}, fmt.Errorf("%w: missing PST signature", ErrNotPST)
	}
	if len(b) < headerSize {
		return header{}, damaged("header", "file ends inside the header")
	}
	if err := checkFormat(b); err != nil {
		return header{}, err
	}
	h := header{crypt: b[offCrypt]}
	switch h.crypt {
	case cryptNone, cryptPermut:
	case cryptCyclic:
		return header{}, fmt.Errorf("%w: compressible encryption is not supported", ErrEncrypted)
	default:
		return header{}, damaged("header", fmt.Sprintf("unknown encryption method %d", h.crypt))
	}
	h.nbt = bref{le64(b[offRootNBT:]), leInt64(b[offRootNBT+8:])}
	h.bbt = bref{le64(b[offRootBBT:]), leInt64(b[offRootBBT+8:])}
	for _, ref := range []bref{h.nbt, h.bbt} {
		if ref.ib < headerSize || ref.ib+pageSize > size {
			return header{}, damaged("header", "B-tree root is outside the file")
		}
	}
	return h, nil
}

// checkFormat refuses files that are not a 512-byte-page Unicode PST.
func checkFormat(b []byte) error {
	switch string(b[8:10]) {
	case "SM":
	case "SO":
		return fmt.Errorf("%w: this is an OST file, export a PST instead", ErrNotPST)
	default:
		return fmt.Errorf("%w: unknown client signature", ErrNotPST)
	}
	switch ver := le16(b[offVer:]); ver {
	case 14, 15:
		return fmt.Errorf("%w: this is an ANSI (32-bit) PST", ErrANSI)
	case 21, 23:
		return nil
	case 36, 37:
		return fmt.Errorf("%w: the 4K-page format (version %d) is not supported", ErrANSI, ver)
	default:
		return fmt.Errorf("%w: unknown file version %d", ErrNotPST, ver)
	}
}
