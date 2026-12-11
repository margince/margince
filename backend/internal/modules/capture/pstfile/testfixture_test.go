// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"sort"
	"time"
)

type wrcpt struct {
	name, smtp, email string
	kind              uint32
}

type watt struct {
	name, ctype string
	method      uint32
	data        []byte
}

type wmsg struct {
	subject, id, plain, html, transport string
	sender, senderEmail                 string
	delivered, submitted, modified      time.Time
	rcpts                               []wrcpt
	atts                                []watt
	latin1                              bool
	rtf                                 []byte // compressed RTF body
	cpid                                int    // message code page, 1252 when zero
}

type wfolder struct {
	name, class string
	role        string // the special role the store records for this folder
	nid         uint32
	kids        []*wfolder
	msgs        []*wmsg
}

type ids struct{ folder, msg uint32 }

func (i *ids) folderNID() uint32 { i.folder++; return (0x400+i.folder)<<5 | 2 }
func (i *ids) msgNID() uint32    { i.msg++; return (0x10000+i.msg)<<5 | 4 }

// buildPST writes the whole file: store, root folder, the mail tree below a
// top folder, then both B-trees and the header.
func buildPST(top *wfolder, o wopts) []byte {
	w := newWriter(o)
	var seq ids
	topNID := seq.folderNID()
	entry := concat(make([]byte, 20), u32(topNID))
	store := []wprop{pUni(propDisplayName, "Test store")}
	if !w.o.noSubtree {
		store = append(store, pBinary(propIPMSubtree, entry))
	}
	if w.o.password {
		store = append(store, pInt(propPassword, 0xCAFE))
	}
	root := w.pc([]wprop{pUni(propDisplayName, "Root")})
	root.nid = nidRootFolder
	w.addNode(root, 0)
	w.folderTables(nidRootFolder, []uint32{topNID}, nil, nidRootFolder)
	w.writeFolder(top, topNID, nidRootFolder, &seq)
	store = append(store, roleProps(top)...)
	n := w.pc(store)
	n.nid = nidMessageStore
	w.addNode(n, 0)
	return w.finish()
}

var (
	hierCols     = []wcol{{propDisplayName, ptUnicode, 4}}
	contentsCols = []wcol{{propSubject, ptUnicode, 4}, {propDeliveryTime, ptTime, 8}}
)

// folderTables writes the hierarchy and contents tables of one folder.
func (w *pstWriter) folderTables(folder uint32, kids, msgs []uint32, parent uint32) {
	var hrows, crows []wrow
	for _, k := range kids {
		hrows = append(hrows, wrow{id: k, cells: map[uint16][]byte{propDisplayName: u16s2("x")}})
	}
	for _, m := range msgs {
		crows = append(crows, wrow{id: m, cells: map[uint16][]byte{propSubject: u16s2("s"), propDeliveryTime: make([]byte, 8)}})
	}
	h := w.tc(hierCols, hrows)
	h.nid = tableNID(folder, kindHierarchy)
	w.addNode(h, parent)
	c := w.tc(contentsCols, crows)
	c.nid = tableNID(folder, kindContents)
	w.addNode(c, parent)
}

func u16s2(s string) []byte { return concat(u16s(s)...) }

// roleProps writes the store's pointers to the folders that carry a role.
// The junk folder is the fifth value of a multi-valued entry-id list.
func roleProps(f *wfolder) []wprop {
	entry := concat(make([]byte, 20), u32(f.nid))
	var out []wprop
	switch f.role {
	case "sent":
		out = append(out, pBinary(propSentMailEntry, entry))
	case "deleted":
		out = append(out, pBinary(propWastebasketEntry, entry))
	case "junk":
		const count = 5
		list := u32(count)
		for i := range count {
			list = append(list, u32(uint32(4+4*count+i*len(entry)))...)
		}
		for range count {
			list = append(list, entry...)
		}
		out = append(out, wprop{propAdditionalRen, ptBinary | ptMultiBit, list})
	}
	for _, k := range f.kids {
		out = append(out, roleProps(k)...)
	}
	return out
}

func (w *pstWriter) writeFolder(f *wfolder, nid, parent uint32, seq *ids) {
	f.nid = nid
	props := []wprop{pUni(propDisplayName, f.name)}
	if f.class != "" {
		props = append(props, pUni(propContainerClass, f.class))
	}
	p := w.pc(props)
	p.nid = nid
	w.addNode(p, parent)
	var kids, msgs []uint32
	kidNodes := map[uint32]*wfolder{}
	for _, k := range f.kids {
		id := seq.folderNID()
		kids = append(kids, id)
		kidNodes[id] = k
	}
	for _, m := range f.msgs {
		id := seq.msgNID()
		msgs = append(msgs, id)
		w.writeMessage(m, id, nid)
	}
	w.folderTables(nid, kids, msgs, nid)
	for _, id := range kids {
		w.writeFolder(kidNodes[id], id, nid, seq)
	}
}

func (w *pstWriter) writeMessage(m *wmsg, nid, parent uint32) {
	cp := 1252
	if m.cpid != 0 {
		cp = m.cpid
	}
	props := []wprop{pUni(0x001A, "IPM.Note"), pInt(propCPID, uint32(cp))}
	str := func(id uint16, s string) {
		if s == "" {
			return
		}
		if m.latin1 {
			props = append(props, p8(id, []byte(s)))
			return
		}
		props = append(props, pUni(id, s))
	}
	str(propSubject, m.subject)
	str(propBody, m.plain)
	str(propMessageID, m.id)
	str(propTransportHdrs, m.transport)
	str(propSenderName, m.sender)
	str(propSenderSMTP, m.senderEmail)
	if m.html != "" {
		props = append(props, pBinary(propHTML, []byte(m.html)))
	}
	if m.rtf != nil {
		props = append(props, pBinary(propRTFCompressed, m.rtf))
	}
	if !m.delivered.IsZero() {
		props = append(props, pTimeProp(propDeliveryTime, m.delivered))
	}
	if !m.modified.IsZero() {
		props = append(props, pTimeProp(propModified, m.modified))
	}
	if !m.submitted.IsZero() {
		props = append(props, pTimeProp(propSubmitTime, m.submitted))
	}
	n := w.pc(props)
	n.nid = nid
	if len(m.rcpts) > 0 {
		n.subs = append(n.subs, w.recipientTable(m.rcpts))
	}
	if len(m.atts) > 0 {
		n.subs = append(n.subs, w.attachments(m.atts)...)
	}
	w.addNode(n, parent)
}

func (w *pstWriter) recipientTable(rs []wrcpt) *wnode {
	cols := []wcol{{propRecipType, ptInt32, 4}, {propDisplayName, ptUnicode, 4}, {propRecipSMTP, ptUnicode, 4}, {propEmailAddress, ptUnicode, 4}}
	var rows []wrow
	for i, r := range rs {
		cells := map[uint16][]byte{propRecipType: u32(r.kind), propDisplayName: u16s2(r.name)}
		if r.smtp != "" {
			cells[propRecipSMTP] = u16s2(r.smtp)
		}
		if r.email != "" {
			cells[propEmailAddress] = u16s2(r.email)
		}
		rows = append(rows, wrow{id: uint32(i + 1), cells: cells})
	}
	t := w.tc(cols, rows)
	t.nid = nidRecipientTable
	return t
}

// attachments returns the attachment table plus one property-context subnode
// per attachment. Large data lands in that attachment's own subnode.
func (w *pstWriter) attachments(as []watt) []*wnode {
	var out []*wnode
	var rows []wrow
	for i, a := range as {
		nid := uint32(0x8000+i+1)<<5 | 5
		props := []wprop{pUni(propAttachLong, a.name), pUni(propAttachMime, a.ctype), pInt(propAttachMethod, a.method)}
		if a.data != nil {
			props = append(props, pBinary(propAttachData, a.data))
		}
		p := w.pc(props)
		p.nid = nid
		out = append(out, p)
		rows = append(rows, wrow{id: nid, cells: map[uint16][]byte{propAttachMethod: u32(a.method)}})
	}
	t := w.tc([]wcol{{propAttachMethod, ptInt32, 4}}, rows)
	t.nid = nidAttachmentTable
	return append(out, t)
}

// btree writes one B-tree and returns its root reference.
func (w *pstWriter) btree(ptype byte, entries [][]byte, leafSize int) bref {
	sort.Slice(entries, func(i, j int) bool { return leNum(entries[i][:8]) < leNum(entries[j][:8]) })
	cap1 := func(size int) int {
		c := pageBody / size
		if w.o.pageFan > 0 {
			c = min(c, w.o.pageFan)
		}
		return c
	}
	type pg struct {
		key []byte
		ref bref
	}
	write := func(group [][]byte, size, level int) pg {
		w.buf = pad(w.buf, pageSize)
		ib := len(w.buf)
		p := make([]byte, pageSize)
		for i, e := range group {
			copy(p[i*size:], e)
		}
		p[488], p[489], p[490], p[491] = byte(len(group)), byte(pageBody/size), byte(size), byte(level)
		p[496], p[497] = ptype, ptype
		copy(p[500:], u32(blockCRC(p[:496])))
		copy(p[504:], u64(uint64(ib)))
		w.buf = append(w.buf, p...)
		key := make([]byte, 8)
		if len(group) > 0 {
			copy(key, group[0][:8])
		}
		return pg{key, bref{uint64(ib), int64(ib)}}
	}
	var level []pg
	for i := 0; i < len(entries) || i == 0; i += cap1(leafSize) {
		level = append(level, write(entries[i:min(i+cap1(leafSize), len(entries))], leafSize, 0))
	}
	for lv := 1; len(level) > 1; lv++ {
		var up []pg
		for i := 0; i < len(level); i += cap1(btEntrySize) {
			var group [][]byte
			for _, c := range level[i:min(i+cap1(btEntrySize), len(level))] {
				group = append(group, concat(c.key, u64(c.ref.bid), u64(uint64(c.ref.ib))))
			}
			up = append(up, write(group, btEntrySize, lv))
		}
		level = up
	}
	return level[0].ref
}

func (w *pstWriter) finish() []byte {
	nbt := w.btree(ptypeNBT, w.nbt, nbtEntrySize)
	bbt := w.btree(ptypeBBT, w.bbt, bbtEntrySize)
	w.buf = pad(w.buf, pageSize)
	h := w.buf[:headerSize]
	copy(h, "!BDN")
	copy(h[8:], "SM")
	copy(h[offVer:], u16(int(w.o.version)))
	copy(h[offRootNBT:], concat(u64(nbt.bid), u64(uint64(nbt.ib))))
	copy(h[offRootBBT:], concat(u64(bbt.bid), u64(uint64(bbt.ib))))
	h[512], h[offCrypt] = 0x80, w.o.crypt
	return w.buf
}
