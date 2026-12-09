// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"fmt"
	"slices"
)

const (
	heapSig       = 0xEC
	sigPC         = 0xBC
	sigTC         = 0x7C
	sigBTH        = 0xB5
	maxBTHLevels  = 8
	maxHeapBlocks = 64
)

// heap is a heap-on-node: each data block is one heap page. A page map at the
// end of the page delimits the allocations that a heap id points to.
type heap struct {
	d        *dataTree
	cache    map[int][]byte
	userRoot uint32
}

func openHeap(d *dataTree, clientSig byte) (*heap, error) {
	if len(d.leaves) == 0 {
		return nil, damaged("heap", "node has no data")
	}
	b, err := d.block(0)
	if err != nil {
		return nil, err
	}
	if len(b) < 12 || b[2] != heapSig || b[3] != clientSig {
		return nil, damaged("heap", "heap header or client signature does not match")
	}
	return &heap{d: d, cache: map[int][]byte{}, userRoot: le32(b[4:])}, nil
}

func (h *heap) page(i int) ([]byte, error) {
	if p, ok := h.cache[i]; ok {
		return p, nil
	}
	p, err := h.d.block(i)
	if err != nil {
		return nil, err
	}
	if len(h.cache) >= maxHeapBlocks {
		clear(h.cache)
	}
	h.cache[i] = p
	return p, nil
}

// item resolves a heap id (type bits zero, 11-bit index from 1, 16-bit page)
// to the bytes of that allocation.
func (h *heap) item(hid uint32) ([]byte, error) {
	idx, blk := int(hid>>5)&0x7FF, int(hid>>16)
	if hid&0x1F != 0 || idx == 0 {
		return nil, damaged("heap", fmt.Sprintf("heap id %#x is not an allocation", hid))
	}
	p, err := h.page(blk)
	if err != nil {
		return nil, err
	}
	if len(p) < 2 {
		return nil, damaged("heap", "page is too short")
	}
	pm := le16(p)
	if pm+4 > len(p) {
		return nil, damaged("heap", "page map is outside its page")
	}
	cAlloc := le16(p[pm:])
	if idx > cAlloc || pm+4+2*(cAlloc+1) > len(p) {
		return nil, damaged("heap", fmt.Sprintf("allocation %d is not in the page map", idx))
	}
	start, end := le16(p[pm+4+2*(idx-1):]), le16(p[pm+4+2*idx:])
	if start > end || end > pm {
		return nil, damaged("heap", "allocation bounds are invalid")
	}
	return p[start:end], nil
}

// maxBTHIndexEntries bounds the index records one walk follows. A real index
// holds one entry per few hundred rows, so this is far above any legitimate table.
const maxBTHIndexEntries = 1 << 16

// bthLayout reports whether a BTH header describes the record sizes and depth the caller reads.
func bthLayout(hdr []byte, wantKey, wantEnt int) bool {
	return len(hdr) >= 8 && hdr[0] == sigBTH && int(hdr[1]) == wantKey && int(hdr[2]) == wantEnt && hdr[3] <= maxBTHLevels
}

// cutOff reports whether bytes other than padding follow the last whole record.
func cutOff(recs []byte, size int) bool {
	return slices.ContainsFunc(recs[len(recs)-len(recs)%size:], func(b byte) bool { return b != 0 })
}

// bthWalk visits every leaf record of a B-tree-on-heap. Keys and records have
// fixed sizes, checked against what the caller expects, so a wrong header
// cannot make the caller misread records.
func (h *heap) bthWalk(hid uint32, wantKey, wantEnt, maxRecords int, fn func(key, ent []byte) error) error {
	hdr, err := h.item(hid)
	if err != nil {
		return err
	}
	if !bthLayout(hdr, wantKey, wantEnt) {
		return damaged("BTH", "header does not describe the expected record layout")
	}
	count, index := 0, 0
	var walk func(hid uint32, level int) error
	walk = func(hid uint32, level int) error {
		if hid == 0 {
			return nil
		}
		recs, err := h.item(hid)
		if err != nil {
			return err
		}
		size := wantKey + wantEnt
		if level > 0 {
			size = wantKey + 4
		}
		// Allocations are padded to 8 bytes with zeros. Anything else after the
		// last whole record is a cut-off record. Dropping it silently would make
		// the table look shorter than it is.
		if cutOff(recs, size) {
			return damaged("BTH", "an allocation ends with a partial record")
		}
		for off := 0; off+size <= len(recs); off += size {
			rec := recs[off : off+size]
			// Index entries have their own work limit, so a table of exactly
			// maxRecords rows is never refused for its index. A tree whose
			// entries refer to each other still ends.
			if level > 0 {
				if index++; index > maxBTHIndexEntries {
					return fmt.Errorf("%w: table index has more than %d entries", ErrTooLarge, maxBTHIndexEntries)
				}
				if err := walk(le32(rec[wantKey:]), level-1); err != nil {
					return err
				}
				continue
			}
			if count++; count > maxRecords {
				return fmt.Errorf("%w: table has more than %d records", ErrTooLarge, maxRecords)
			}
			if err := fn(rec[:wantKey], rec[wantKey:]); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(le32(hdr[4:]), int(hdr[3]))
}
