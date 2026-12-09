// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"slices"
	"sort"
	"time"
	"unicode/utf16"
)

// This file is a minimal PST writer for tests. It is written from the MS-PST
// layout rules, not from the reader, so a reader bug cannot hide behind a
// writer that shares it. The repository must not carry a real mailbox.

type wopts struct {
	crypt     byte
	version   uint16
	pageFan   int  // entries per B-tree page, to force deeper trees
	bthFan    int  // records per BTH node
	subFan    int  // subnode entries per SLBLOCK
	treeFan   int  // data blocks per extended block
	heapPage  int  // soft heap page size, to force multi-page heaps
	subRows   bool // keep table rows in a subnode
	bigValue  int  // property values above this size go to a subnode
	password  bool
	noSubtree bool
}

func (o wopts) withDefaults() wopts {
	if o.version == 0 {
		o.version = 23
	}
	if o.bthFan == 0 {
		o.bthFan = 400 // a BTH node must fit one heap page
	}
	if o.treeFan == 0 {
		o.treeFan = 1021
	}
	if o.subFan == 0 {
		o.subFan = 340
	}
	if o.heapPage == 0 {
		o.heapPage = maxBlockData
	}
	if o.bigValue == 0 {
		o.bigValue = 3000
	}
	return o
}

type wnode struct {
	nid    uint32
	data   []byte
	chunks [][]byte
	subs   []*wnode
}

type pstWriter struct {
	o      wopts
	buf    []byte
	bbt    [][]byte
	nbt    [][]byte
	next   uint64
	enc    [256]byte
	subIdx uint32
}

func newWriter(o wopts) *pstWriter {
	w := &pstWriter{o: o.withDefaults(), buf: make([]byte, 1024), next: 1}
	for plain, coded := range permuteDecode {
		w.enc[coded] = byte(plain)
	}
	return w
}

func pad(b []byte, to int) []byte {
	for len(b)%to != 0 {
		b = append(b, 0)
	}
	return b
}

func u16(v int) []byte    { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
func u64(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

func (w *pstWriter) addBlock(data []byte, internal bool) uint64 {
	if len(data) > maxBlockData {
		panic("test writer: block too large")
	}
	bid := w.next << 2
	if internal {
		bid |= bidInternal
	}
	w.next++
	w.buf = pad(w.buf, 64)
	ib := len(w.buf)
	blk := make([]byte, (len(data)+trailerSize+63)&^63)
	for i, c := range data {
		if w.o.crypt == cryptPermut && !internal {
			c = w.enc[c]
		}
		blk[i] = c
	}
	tr := blk[len(blk)-trailerSize:]
	copy(tr, u16(len(data)))
	copy(tr[4:], u32(blockCRC(blk[:len(data)])))
	copy(tr[8:], u64(bid))
	w.buf = append(w.buf, blk...)
	w.bbt = append(w.bbt, concat(u64(bid), u64(uint64(ib)), u16(len(data)), u16(2), u32(0)))
	return bid
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func chunk(data []byte, size int) [][]byte {
	var out [][]byte
	for len(data) > size {
		out = append(out, data[:size])
		data = data[size:]
	}
	return append(out, data)
}

// tree stores chunks as a data tree: a bare block or an XBLOCK. It uses an
// XXBLOCK when one extended block cannot hold all the chunks.
func (w *pstWriter) tree(chunks [][]byte) uint64 {
	if len(chunks) == 0 || (len(chunks) == 1 && len(chunks[0]) == 0) {
		return 0
	}
	if len(chunks) == 1 {
		return w.addBlock(chunks[0], false)
	}
	total, leaves := 0, []uint64{}
	for _, c := range chunks {
		total += len(c)
		leaves = append(leaves, w.addBlock(c, false))
	}
	xblock := func(level int, total int, bids []uint64) uint64 {
		b := []byte{1, byte(level)}
		b = append(b, u16(len(bids))...)
		b = append(b, u32(uint32(total))...)
		for _, id := range bids {
			b = append(b, u64(id)...)
		}
		return w.addBlock(b, true)
	}
	if len(leaves) <= w.o.treeFan {
		return xblock(1, total, leaves)
	}
	var seconds []uint64
	for i := 0; i < len(leaves); i += w.o.treeFan {
		end := min(i+w.o.treeFan, len(leaves))
		sum := 0
		for _, c := range chunks[i:end] {
			sum += len(c)
		}
		seconds = append(seconds, xblock(1, sum, leaves[i:end]))
	}
	return xblock(2, total, seconds)
}

// emit stores a node's data and subnode tree and returns the two block ids.
func (w *pstWriter) emit(n *wnode) (data, sub uint64) {
	chunks := n.chunks
	if chunks == nil {
		chunks = chunk(n.data, maxBlockData)
	}
	data = w.tree(chunks)
	if len(n.subs) == 0 {
		return data, 0
	}
	sort.Slice(n.subs, func(i, j int) bool { return n.subs[i].nid < n.subs[j].nid })
	type ent struct {
		nid        uint32
		data, subs uint64
	}
	var ents []ent
	for _, s := range n.subs {
		d, sb := w.emit(s)
		ents = append(ents, ent{s.nid, d, sb})
	}
	var slBlocks [][]byte
	var firsts []uint32
	for i := 0; i < len(ents); i += w.o.subFan {
		b := []byte{2, 0}
		group := ents[i:min(i+w.o.subFan, len(ents))]
		b = append(b, u16(len(group))...)
		b = append(b, u32(0)...)
		for _, e := range group {
			b = append(b, concat(u64(uint64(e.nid)), u64(e.data), u64(e.subs))...)
		}
		slBlocks = append(slBlocks, b)
		firsts = append(firsts, group[0].nid)
	}
	if len(slBlocks) == 1 {
		return data, w.addBlock(slBlocks[0], true)
	}
	b := concat([]byte{2, 1}, u16(len(slBlocks)), u32(0))
	for i, sl := range slBlocks {
		b = append(b, concat(u64(uint64(firsts[i])), u64(w.addBlock(sl, true)))...)
	}
	return data, w.addBlock(b, true)
}

func (w *pstWriter) addNode(n *wnode, parent uint32) {
	d, s := w.emit(n)
	w.nbt = append(w.nbt, concat(u64(uint64(n.nid)), u64(d), u64(s), u32(parent), u32(0)))
}

// heapBuilder lays out a heap-on-node. Allocations are 8-byte aligned, as
// Outlook writes them.
type heapBuilder struct {
	sig   byte
	cap   int
	pages [][]byte
	offs  [][]int
}

func (w *pstWriter) newHeap(sig byte) *heapBuilder {
	h := &heapBuilder{sig: sig, cap: w.o.heapPage}
	h.newPage()
	return h
}

func (h *heapBuilder) newPage() {
	head := 2
	if len(h.pages) == 0 {
		head = 12
	}
	h.pages = append(h.pages, make([]byte, head))
	h.offs = append(h.offs, []int{head})
}

// alloc stores a structure padded to 8 bytes, as real heaps lay them out.
func (h *heapBuilder) alloc(b []byte) uint32 { return h.put(b, true) }

// allocExact stores a property value with its exact length. The page map has
// only boundaries, so padding after a value would read back as part of it.
func (h *heapBuilder) allocExact(b []byte) uint32 { return h.put(b, false) }

func (h *heapBuilder) put(b []byte, aligned bool) uint32 {
	last := len(h.pages) - 1
	n := len(h.offs[last]) - 1
	if n > 0 && len(h.pages[last])+len(b)+16+2*(n+3) > h.cap {
		h.newPage()
		last, n = last+1, 0
	}
	h.pages[last] = append(h.pages[last], b...)
	if aligned {
		h.pages[last] = pad(h.pages[last], 8)
	}
	h.offs[last] = append(h.offs[last], len(h.pages[last]))
	return uint32(last)<<16 | uint32(n+1)<<5
}

// finishPages returns one byte slice per page, ready to be separate blocks.
func (h *heapBuilder) finishPages(userRoot uint32) [][]byte {
	out := make([][]byte, len(h.pages))
	for i, p := range h.pages {
		offs := h.offs[i]
		pm := len(p)
		page := append([]byte(nil), p...)
		page = append(page, u16(len(offs)-1)...)
		page = append(page, u16(0)...)
		for _, o := range offs {
			page = append(page, u16(o)...)
		}
		copy(page, u16(pm))
		if i == 0 {
			page[2], page[3] = heapSig, h.sig
			copy(page[4:], u32(userRoot))
		}
		out[i] = page
	}
	return out
}

type bthNode struct {
	key []byte
	hid uint32
}

// bth stores records (key then entry bytes) as a B-tree-on-heap and returns
// the header's heap id.
func (w *pstWriter) bth(h *heapBuilder, keySize, entSize int, recs [][]byte) uint32 {
	sort.Slice(recs, func(i, j int) bool { return leNum(recs[i][:keySize]) < leNum(recs[j][:keySize]) })
	var nodes []bthNode
	fan := w.o.bthFan
	for i := 0; i < len(recs); i += fan {
		group := recs[i:min(i+fan, len(recs))]
		nodes = append(nodes, bthNode{group[0][:keySize], h.alloc(concat(group...))})
	}
	level := 0
	for len(nodes) > 1 {
		var up []bthNode
		for i := 0; i < len(nodes); i += fan {
			var items [][]byte
			group := nodes[i:min(i+fan, len(nodes))]
			for _, n := range group {
				items = append(items, concat(n.key, u32(n.hid)))
			}
			up = append(up, bthNode{group[0].key, h.alloc(concat(items...))})
		}
		nodes, level = up, level+1
	}
	root := uint32(0)
	if len(nodes) == 1 {
		root = nodes[0].hid
	}
	return h.alloc([]byte{sigBTH, byte(keySize), byte(entSize), byte(level), byte(root), byte(root >> 8), byte(root >> 16), byte(root >> 24)})
}

func leNum(b []byte) uint64 {
	var v uint64
	for _, c := range slices.Backward(b) {
		v = v<<8 | uint64(c)
	}
	return v
}

// valueHNID stores a variable-size value in the heap or, when large, in a
// subnode of the owning node, and returns the reference.
func (w *pstWriter) valueHNID(h *heapBuilder, subs *[]*wnode, val []byte) uint32 {
	switch {
	case len(val) == 0:
		return 0
	case len(val) > w.o.bigValue:
		w.subIdx++
		nid := w.subIdx<<5 | 0x1F
		*subs = append(*subs, &wnode{nid: nid, data: val})
		return nid
	}
	return h.allocExact(val)
}

type wprop struct {
	id, typ uint16
	val     []byte
}

func pUni(id uint16, s string) wprop {
	return wprop{id, ptUnicode, concat(u16s(s)...)}
}

func u16s(s string) [][]byte {
	var out [][]byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = append(out, u16(int(c)))
	}
	return out
}

func p8(id uint16, s []byte) wprop      { return wprop{id, ptString8, s} }
func pInt(id uint16, v uint32) wprop    { return wprop{id, ptInt32, u32(v)} }
func pBinary(id uint16, b []byte) wprop { return wprop{id, ptBinary, b} }
func pTimeProp(id uint16, t time.Time) wprop {
	ticks := uint64(t.Unix()+11644473600) * 10_000_000
	return wprop{id, ptTime, u64(ticks)}
}

// pc builds a property context node: one data block per heap page, plus
// subnodes for large values.
func (w *pstWriter) pc(props []wprop) *wnode {
	h := w.newHeap(sigPC)
	var subs []*wnode
	var recs [][]byte
	for _, p := range props {
		hnid := uint32(0)
		if variable(p.typ) {
			hnid = w.valueHNID(h, &subs, p.val)
		} else {
			hnid = binary.LittleEndian.Uint32(pad(append([]byte(nil), p.val...), 4))
		}
		recs = append(recs, concat(u16(int(p.id)), u16(int(p.typ)), u32(hnid)))
	}
	root := w.bth(h, 2, 6, recs)
	return &wnode{chunks: h.finishPages(root), subs: subs}
}

type wcol struct {
	id, typ uint16
	size    int
}

type wrow struct {
	id    uint32
	cells map[uint16][]byte
}

// tc builds a table context. Cells of variable types go through the heap.
func (w *pstWriter) tc(cols []wcol, rows []wrow) *wnode {
	cols = append([]wcol{{0x67F2, ptInt32, 4}, {0x67F3, ptInt32, 4}}, cols...)
	offs := map[uint16]int{}
	end, ends := 0, map[int]int{}
	for _, size := range []int{8, 4, 2, 1} {
		for _, c := range cols {
			if c.size == size {
				offs[c.id] = end
				end += size
			}
		}
		ends[size] = end
	}
	end1b := end
	rowSize := end1b + (len(cols)+7)/8
	sort.Slice(cols, func(i, j int) bool {
		return uint32(cols[i].id)<<16|uint32(cols[i].typ) < uint32(cols[j].id)<<16|uint32(cols[j].typ)
	})
	h := w.newHeap(sigTC)
	var subs []*wnode
	var matrix []byte
	var idx [][]byte
	for i, r := range rows {
		row := make([]byte, rowSize)
		for bit, c := range cols {
			v, ok := r.cells[c.id]
			if c.id == 0x67F2 || c.id == 0x67F3 {
				ok = true
			}
			if !ok {
				continue
			}
			row[end1b+bit/8] |= 0x80 >> (bit % 8)
			switch {
			case c.id == 0x67F2:
				copy(row[offs[c.id]:], u32(r.id))
			case variable(c.typ) && c.size == 4:
				copy(row[offs[c.id]:], u32(w.valueHNID(h, &subs, v)))
			default:
				copy(row[offs[c.id]:], v)
			}
		}
		matrix = append(matrix, row...)
		idx = append(idx, concat(u32(r.id), u32(uint32(i))))
	}
	info := []byte{sigTC, byte(len(cols))}
	for _, v := range []int{ends[4], ends[2], end1b, rowSize} {
		info = append(info, u16(v)...)
	}
	rowIndex := w.bth(h, 4, 4, idx)
	if len(rows) == 0 {
		rowIndex = 0
	}
	hnidRows := uint32(0)
	switch {
	case len(matrix) == 0:
	case w.o.subRows || len(matrix) > 3500:
		per := rowBlockSize / rowSize
		var blocks [][]byte
		for i := 0; i < len(rows); i += per {
			blocks = append(blocks, matrix[i*rowSize:min(i+per, len(rows))*rowSize])
		}
		w.subIdx++
		nid := w.subIdx<<5 | 0x1F
		subs = append(subs, &wnode{nid: nid, chunks: blocks})
		hnidRows = nid
	default:
		hnidRows = h.alloc(matrix)
	}
	info = append(info, u32(rowIndex)...)
	info = append(info, u32(hnidRows)...)
	info = append(info, u32(0)...)
	for _, c := range cols {
		info = append(info, concat(u16(int(c.typ)), u16(int(c.id)), u16(offs[c.id]), []byte{byte(c.size)}, []byte{byte(indexOf(cols, c.id))})...)
	}
	pages := h.finishPages(h.alloc(info))
	return &wnode{chunks: pages, subs: subs}
}

func indexOf(cols []wcol, id uint16) int {
	for i, c := range cols {
		if c.id == id {
			return i
		}
	}
	return -1
}
