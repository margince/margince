// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"fmt"
	"hash/crc32"
	"math"
)

const (
	maxBlockData = 8176
	trailerSize  = 16
	bidInternal  = 2
)

// readBlock returns the decoded data of one block. The trailer repeats the
// size and id, and the CRC guards the stored bytes. Internal blocks
// (data-tree and subnode tables) are never permuted.
func (r *Reader) readBlock(bid uint64) ([]byte, error) {
	e, err := r.btFind(r.hdr.bbt, ptypeBBT, bid, bbtEntrySize)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, damaged("block", fmt.Sprintf("block %#x is not in the block B-tree", bid))
	}
	ib, cb := leInt64(e[8:]), le16(e[16:])
	if cb == 0 || cb > maxBlockData {
		return nil, damaged("block", fmt.Sprintf("block %#x has size %d", bid, cb))
	}
	total := (cb + trailerSize + 63) &^ 63
	if err := r.reading.take(int64(total)); err != nil {
		return nil, err
	}
	raw, err := r.readAt(ib, total, "block")
	if err != nil {
		return nil, err
	}
	r.decoded += int64(total)
	tr := raw[total-trailerSize:]
	if le16(tr) != cb || le64(tr[8:])&^1 != bid&^1 {
		return nil, damaged("block", fmt.Sprintf("trailer of block %#x does not match its index entry", bid))
	}
	data := raw[:cb]
	// The CRC covers the stored bytes. A flipped byte that keeps the size and
	// id is caught before it can pass for an intact attachment.
	if le32(tr[4:]) != blockCRC(data) {
		return nil, damaged("block", fmt.Sprintf("block %#x fails its checksum", bid))
	}
	if r.hdr.crypt == cryptPermut && bid&bidInternal == 0 {
		for i, c := range data {
			data[i] = permuteDecode[c]
		}
	}
	return data, nil
}

// dataTree is the ordered list of data blocks that make up one node's data.
type dataTree struct {
	r      *Reader
	leaves []uint64
	total  int64
}

func (r *Reader) openData(bid uint64) (*dataTree, error) {
	d := &dataTree{r: r, total: -1}
	if bid&^1 == 0 {
		d.total = 0
		return d, nil
	}
	if bid&bidInternal == 0 {
		d.leaves = []uint64{bid}
		return d, nil
	}
	b, err := r.readBlock(bid)
	if err != nil {
		return nil, err
	}
	if len(b) < 8 || b[0] != 1 || (b[1] != 1 && b[1] != 2) {
		return nil, damaged("data tree", "extended block header is invalid")
	}
	d.total = int64(le32(b[4:]))
	if d.total > r.size {
		return nil, damaged("data tree", "declared data is larger than the file")
	}
	if err := d.collect(b, int(b[1])); err != nil {
		return nil, err
	}
	return d, nil
}

// collect appends the leaf bids of an XBLOCK (level 1) or XXBLOCK (level 2).
// A block takes at least 64 bytes of file, which bounds the leaf count.
func (d *dataTree) collect(b []byte, level int) error {
	cEnt := le16(b[2:])
	if len(b) < 8+8*cEnt {
		return damaged("data tree", "extended block is shorter than its entry count")
	}
	for i := range cEnt {
		bid := le64(b[8+8*i:])
		if level == 2 {
			sub, err := d.r.readBlock(bid)
			if err != nil {
				return err
			}
			if len(sub) < 8 || sub[0] != 1 || sub[1] != 1 {
				return damaged("data tree", "second-level entry is not an extended block")
			}
			if err := d.collect(sub, 1); err != nil {
				return err
			}
			continue
		}
		if bid&bidInternal != 0 {
			return damaged("data tree", "leaf entry is an internal block")
		}
		if int64(len(d.leaves)) > d.r.size/64+1 {
			return damaged("data tree", "more blocks than the file can hold")
		}
		d.leaves = append(d.leaves, bid)
	}
	return nil
}

func (d *dataTree) block(i int) ([]byte, error) {
	if i < 0 || i >= len(d.leaves) {
		return nil, damaged("data tree", fmt.Sprintf("block index %d is outside the node", i))
	}
	return d.r.readBlock(d.leaves[i])
}

// all concatenates the node's data, refusing past limit bytes so one huge
// attachment cannot exhaust the memory budget.
func (d *dataTree) all(limit int64) ([]byte, error) {
	if d.total > limit {
		return nil, fmt.Errorf("%w: node holds %d bytes, limit %d", ErrTooLarge, d.total, limit)
	}
	var out []byte
	for i := range d.leaves {
		b, err := d.block(i)
		if err != nil {
			return nil, err
		}
		if int64(len(out)+len(b)) > limit {
			return nil, fmt.Errorf("%w: node data is over %d bytes", ErrTooLarge, limit)
		}
		out = append(out, b...)
	}
	if d.total >= 0 && int64(len(out)) != d.total {
		return nil, damaged("data tree", "block sizes do not add up to the declared size")
	}
	return out, nil
}

// node is one entry of the node B-tree with its subnode tree.
type node struct {
	r       *Reader
	nid     uint32
	bidData uint64
	bidSub  uint64
	tree    *dataTree
}

// nodeByNID returns nil when the node does not exist.
func (r *Reader) nodeByNID(nid uint32) (*node, error) {
	e, err := r.btFind(r.hdr.nbt, ptypeNBT, uint64(nid), nbtEntrySize)
	if err != nil || e == nil {
		return nil, err
	}
	return &node{r: r, nid: nid, bidData: le64(e[8:]), bidSub: le64(e[16:])}, nil
}

func (n *node) data() (*dataTree, error) {
	if n.tree == nil {
		t, err := n.r.openData(n.bidData)
		if err != nil {
			return nil, err
		}
		n.tree = t
	}
	return n.tree, nil
}

// sub looks a nid up in the node's subnode tree: an SLBLOCK of 24-byte
// entries, or an SIBLOCK of 16-byte entries pointing at SLBLOCKs. It returns
// nil when absent.
func (n *node) sub(nid uint32) (*node, bool, error) {
	bid := n.bidSub
	for range 2 {
		if bid&^1 == 0 {
			return nil, false, nil
		}
		b, err := n.r.readBlock(bid)
		if err != nil {
			return nil, false, err
		}
		if len(b) < 8 || b[0] != 2 || b[1] > 1 {
			return nil, false, damaged("subnode", "subnode block header is invalid")
		}
		cEnt, level := le16(b[2:]), int(b[1])
		size := 24
		if level == 1 {
			size = 16
		}
		if len(b) < 8+size*cEnt {
			return nil, false, damaged("subnode", "subnode block is shorter than its entry count")
		}
		next := uint64(0)
		for i := range cEnt {
			e := b[8+size*i:]
			key := uint32(le64(e) & math.MaxUint32)
			if level == 0 && key == nid {
				return &node{r: n.r, nid: nid, bidData: le64(e[8:]), bidSub: le64(e[16:])}, true, nil
			}
			if level == 1 && key <= nid {
				next = le64(e[8:])
			}
		}
		if level == 0 {
			return nil, false, nil
		}
		bid = next
	}
	return nil, false, nil
}

// blockCRC is the format's checksum: the usual CRC-32 table, started from zero
// and not inverted at the end, unlike the library's own wrapper.
func blockCRC(p []byte) uint32 { return ^crc32.Update(math.MaxUint32, crc32.IEEETable, p) }
