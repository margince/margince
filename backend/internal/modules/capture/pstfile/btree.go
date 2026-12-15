// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import "fmt"

const (
	pageSize   = 512
	pageBody   = 488
	ptypeBBT   = 0x80
	ptypeNBT   = 0x81
	maxBTDepth = 8

	nbtEntrySize = 32
	bbtEntrySize = 24
	btEntrySize  = 24
)

// page returns one verified B-tree page. The type byte is stored twice in the
// trailer, so a mismatch is a cheap sign that an offset points at the wrong
// structure.
func (r *Reader) page(ib int64, ptype byte) ([]byte, error) {
	if p, ok := r.pages[ib]; ok && p[496] == ptype {
		return p, nil
	}
	p, err := r.readAt(ib, pageSize, "B-tree page")
	if err != nil {
		return nil, shared(err)
	}
	if p[496] != ptype || p[497] != ptype {
		return nil, shared(damaged("B-tree page", fmt.Sprintf("page at offset %d has type %#x, want %#x", ib, p[496], ptype)))
	}
	// The page CRC covers the 496 bytes before the trailer, so a flipped entry
	// byte is caught before a lookup follows a wrong offset.
	if le32(p[500:]) != blockCRC(p[:496]) {
		return nil, shared(damaged("B-tree page", fmt.Sprintf("page at offset %d fails its checksum", ib)))
	}
	if int(p[488])*int(p[490]) > pageBody {
		return nil, shared(damaged("B-tree page", fmt.Sprintf("page at offset %d overruns its entry area", ib)))
	}
	if int64(len(r.pages))*pageSize >= r.lim.MemoryBudget/4 {
		clear(r.pages)
	}
	r.pages[ib] = p
	return p, nil
}

// btFind descends one B-tree to the leaf entry for key and returns it, or nil
// when the key is absent. Intermediate entries are 24 bytes: key, block id,
// child page offset. Keys compare without the reserved low bit of a block id.
func (r *Reader) btFind(root bref, ptype byte, key uint64, leafSize int) ([]byte, error) {
	mask := uint64(0xFFFFFFFF)
	if ptype == ptypeBBT {
		mask = ^uint64(1)
	}
	key &= mask
	ib, level := root.ib, -1
	for range maxBTDepth + 1 {
		p, err := r.page(ib, ptype)
		if err != nil {
			return nil, err
		}
		cEnt, cbEnt, cLevel := int(p[488]), int(p[490]), int(p[491])
		if level >= 0 && cLevel != level-1 {
			return nil, shared(damaged("B-tree", "page level does not step down"))
		}
		level = cLevel
		want := btEntrySize
		if cLevel == 0 {
			want = leafSize
		}
		if cbEnt != want {
			return nil, shared(damaged("B-tree", fmt.Sprintf("entry size %d, want %d", cbEnt, want)))
		}
		var pick []byte
		for i := range cEnt {
			e := p[i*cbEnt : (i+1)*cbEnt]
			k := le64(e) & mask
			if cLevel == 0 && k == key {
				return e, nil
			}
			if cLevel > 0 && k <= key {
				pick = e
			}
		}
		if cLevel == 0 || pick == nil {
			return nil, nil
		}
		ib = leInt64(pick[16:])
	}
	return nil, shared(damaged("B-tree", "tree is deeper than any valid file"))
}
