// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"fmt"
	"sort"
)

const (
	rowBlockSize = 8176
	colDescSize  = 8
)

type colDesc struct {
	typ             uint16
	off, size, bits int
}

type rowRef struct{ id, index uint32 }

// tc is a table context: a row matrix with fixed-width cells and a bitmap per
// row saying which cells exist. A B-tree maps row id to matrix position.
type tc struct {
	n        *node
	h        *heap
	cols     map[uint16]colDesc
	rowSize  int
	bmOff    int
	rows     []rowRef
	inHeap   []byte
	inSub    *dataTree
	blk      int
	blkBytes []byte
	max      int64
}

func (r *Reader) openTC(n *node) (*tc, error) {
	d, err := n.data()
	if err != nil {
		return nil, err
	}
	h, err := openHeap(d, sigTC)
	if err != nil {
		return nil, err
	}
	info, err := h.item(h.userRoot)
	if err != nil {
		return nil, err
	}
	if len(info) < 22 || info[0] != sigTC || len(info) < 22+colDescSize*int(info[1]) {
		return nil, damaged("table", "table info is shorter than its column list")
	}
	t := &tc{n: n, h: h, cols: map[uint16]colDesc{}, blk: -1, max: r.lim.MemoryBudget}
	t.bmOff, t.rowSize = le16(info[6:]), le16(info[8:])
	if t.rowSize == 0 || t.rowSize > rowBlockSize || t.bmOff > t.rowSize {
		return nil, damaged("table", fmt.Sprintf("row size %d is invalid", t.rowSize))
	}
	for i := range int(info[1]) {
		c := info[22+colDescSize*i:]
		cd := colDesc{typ: leU16(c), off: le16(c[4:]), size: int(c[6]), bits: int(c[7])}
		if cd.off+cd.size > t.bmOff || t.bmOff+cd.bits/8 >= t.rowSize {
			return nil, damaged("table", "column lies outside the row")
		}
		t.cols[leU16(c[2:])] = cd
	}
	if err := t.loadIndex(le32(info[10:]), r.lim.MaxMessages); err != nil {
		return nil, err
	}
	return t, t.loadMatrix(le32(info[14:]))
}

func (t *tc) loadIndex(hid uint32, limit int) error {
	if hid == 0 {
		return nil
	}
	err := t.h.bthWalk(hid, 4, 4, limit, func(k, e []byte) error {
		t.rows = append(t.rows, rowRef{le32(k), le32(e)})
		return nil
	})
	sort.Slice(t.rows, func(i, j int) bool { return t.rows[i].id < t.rows[j].id })
	return err
}

func (t *tc) loadMatrix(hnid uint32) error {
	switch {
	case hnid == 0:
		return nil
	case hnid&0x1F == 0:
		b, err := t.h.item(hnid)
		t.inHeap = b
		return err
	}
	s, ok, err := t.n.sub(hnid)
	if err != nil {
		return err
	}
	if !ok {
		return damaged("table", "row matrix subnode is missing")
	}
	t.inSub, err = s.data()
	return err
}

func (t *tc) count() int { return len(t.rows) }

// rowBytes locates one row. Rows never straddle blocks when the matrix is in
// a subnode, so each block holds a whole number of rows.
func (t *tc) rowBytes(index uint32) ([]byte, error) {
	if t.inSub == nil {
		off := int64(index) * int64(t.rowSize)
		if off+int64(t.rowSize) > int64(len(t.inHeap)) {
			return nil, damaged("table", "row lies outside the row matrix")
		}
		return t.inHeap[off : off+int64(t.rowSize)], nil
	}
	per := rowBlockSize / t.rowSize
	blk := int(index) / per
	if blk != t.blk {
		b, err := t.inSub.block(blk)
		if err != nil {
			return nil, err
		}
		t.blk, t.blkBytes = blk, b
	}
	off := (int(index) % per) * t.rowSize
	if off+t.rowSize > len(t.blkBytes) {
		return nil, damaged("table", "row lies outside its block")
	}
	return t.blkBytes[off : off+t.rowSize], nil
}

// each visits rows in ascending row id, which is a message's node id in a
// contents table, so the visiting order is stable across runs.
func (t *tc) each(fn func(id uint32, row []byte) error) error { return t.eachFrom(0, 0, fn) }

// eachFrom starts at row position skip without reading the rows before it. A
// positive limit ends it after that many rows, before the next row is read.
func (t *tc) eachFrom(skip, limit int, fn func(id uint32, row []byte) error) error {
	if skip >= len(t.rows) {
		return nil
	}
	rows := t.rows[max(skip, 0):]
	if limit > 0 && limit < len(rows) {
		rows = rows[:limit]
	}
	for _, ref := range rows {
		row, err := t.rowBytes(ref.index)
		if err != nil {
			return err
		}
		if err := fn(ref.id, row); err != nil {
			return err
		}
	}
	return nil
}

// cell returns a column's value for one row, or ok=false when the column does
// not exist or the row's bitmap says the cell is empty.
func (t *tc) cell(row []byte, id uint16) ([]byte, uint16, bool, error) {
	c, ok := t.cols[id]
	if !ok || row[t.bmOff+c.bits/8]&(0x80>>(c.bits%8)) == 0 {
		return nil, 0, false, nil
	}
	raw := row[c.off : c.off+c.size]
	if !variable(c.typ) || c.size > 4 {
		return raw, c.typ, true, nil
	}
	if c.size != 4 {
		return nil, 0, false, damaged("table", "variable column is not four bytes wide")
	}
	b, err := hnidValue(t.n, t.h, le32(raw), t.max)
	return b, c.typ, err == nil, err
}
