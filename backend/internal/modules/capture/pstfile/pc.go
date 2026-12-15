// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Property types used by this reader.
const (
	ptInt16    = 0x0002
	ptInt32    = 0x0003
	ptFloat32  = 0x0004
	ptError    = 0x000A
	ptBool     = 0x000B
	ptString8  = 0x001E
	ptUnicode  = 0x001F
	ptTime     = 0x0040
	ptBinary   = 0x0102
	ptObject   = 0x000D
	ptMultiBit = 0x1000
)

const maxProps = 1 << 14

type prop struct {
	typ uint16
	val uint32
}

// pc is a property context: a B-tree-on-heap of property id to value. Getters
// keep the first error in err and return zero values after it. A caller reading
// many properties then checks once at the end.
type pc struct {
	n     *node
	h     *heap
	props map[uint16]prop
	err   error
	max   int64
}

func (r *Reader) openPC(n *node) (*pc, error) {
	d, err := n.data()
	if err != nil {
		return nil, err
	}
	h, err := openHeap(d, sigPC)
	if err != nil {
		return nil, err
	}
	p := &pc{n: n, h: h, props: map[uint16]prop{}, max: r.lim.MemoryBudget}
	err = h.bthWalk(h.userRoot, 2, 6, maxProps, func(k, e []byte) error {
		p.props[leU16(k)] = prop{leU16(e), le32(e[2:])}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// variable reports types whose value lives in the heap or a subnode.
func variable(typ uint16) bool {
	switch typ {
	case ptInt16, ptInt32, ptFloat32, ptError, ptBool:
		return false
	}
	return true
}

// hnidValue resolves a heap-or-subnode reference: heap ids have zero type
// bits, anything else is a subnode id of the owning node.
func hnidValue(n *node, h *heap, hnid uint32, limit int64) ([]byte, error) {
	switch {
	case hnid == 0:
		return nil, nil
	case hnid&0x1F == 0:
		v, err := h.item(hnid)
		if err == nil && int64(len(v)) > limit {
			return nil, fmt.Errorf("%w: value is over %d bytes", ErrTooLarge, limit)
		}
		return v, err
	}
	s, ok, err := n.sub(hnid)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, damaged("property", "value subnode is missing")
	}
	d, err := s.data()
	if err != nil {
		return nil, err
	}
	return d.all(limit)
}

func (p *pc) raw(id uint16, limit int64) ([]byte, uint16, bool) {
	pr, ok := p.props[id]
	if !ok || p.err != nil {
		return nil, 0, false
	}
	if !variable(pr.typ) {
		return binary.LittleEndian.AppendUint32(nil, pr.val), pr.typ, true
	}
	// The configured memory budget caps every read, whatever the caller allows.
	if p.max > 0 {
		limit = min(limit, p.max)
	}
	b, err := hnidValue(p.n, p.h, pr.val, limit)
	if err != nil {
		p.err = err
		return nil, 0, false
	}
	return b, pr.typ, true
}

func (p *pc) bytes(id uint16, limit int64) ([]byte, bool) {
	b, _, ok := p.raw(id, limit)
	return b, ok
}

// maxShortText bounds names and classes, which are never legitimately long.
const maxShortText = 64 << 10

func (p *pc) str(id uint16, cpid int) string { return p.text(id, cpid, maxShortText) }

// text decodes a string property whose UTF-8 form is at most limit bytes. The
// raw read allows what that form can come from. UTF-16 spends two bytes on an
// ASCII character, and an 8-bit encoding never fewer than it yields. The
// decoded size is checked after, so only a body that really exceeds the limit
// fails.
func (p *pc) text(id uint16, cpid int, limit int64) string {
	rawLimit := limit
	if pr, found := p.props[id]; found && pr.typ == ptUnicode {
		rawLimit = limit * 2
	}
	if pr, found := p.props[id]; found && pr.typ == ptString8 && statefulCodepage(cpid) {
		rawLimit = limit * statefulRawFactor
	}
	b, typ, ok := p.raw(id, rawLimit)
	if !ok {
		return ""
	}
	out := decodeText(typ, b, cpid)
	if int64(len(out)) > limit {
		p.err = fmt.Errorf("%w: text is over %d bytes", ErrTooLarge, limit)
		return ""
	}
	return out
}

func (p *pc) u32(id uint16) (uint32, bool) {
	pr, ok := p.props[id]
	if !ok || variable(pr.typ) {
		return 0, false
	}
	return pr.val, true
}

func (p *pc) time(id uint16) time.Time {
	b, typ, ok := p.raw(id, 8)
	if !ok || typ != ptTime {
		return time.Time{}
	}
	return filetime(b)
}

// filetime converts 100ns ticks since 1601 to UTC. Zero means unset. Times
// outside 1970..2200 count as unset, so garbage cannot make a nonsense date.
func filetime(b []byte) time.Time {
	if len(b) < 8 {
		return time.Time{}
	}
	ticks := le64(b)
	const epoch = 11644473600 // seconds between 1601 and 1970
	sec := int64(ticks/10_000_000&math.MaxInt64) - epoch
	if ticks == 0 || sec < 0 || sec > 7_258_118_400 {
		return time.Time{}
	}
	return time.Unix(sec, int64(ticks%10_000_000)*100).UTC()
}

// decodeText turns a string property into UTF-8. 8-bit strings are tried as
// UTF-8 first because many writers store it despite the declared code page.
func decodeText(typ uint16, b []byte, cpid int) string {
	if typ == ptUnicode {
		var sb strings.Builder
		sb.Grow(len(b) / 2 * 3)
		for i := 0; i+1 < len(b); i += 2 {
			c := rune(b[i]) | rune(b[i+1])<<8
			if utf16.IsSurrogate(c) && i+3 < len(b) {
				if d := utf16.DecodeRune(c, rune(b[i+2])|rune(b[i+3])<<8); d != utf8.RuneError {
					sb.WriteRune(d)
					i += 2
					continue
				}
			}
			sb.WriteRune(c)
		}
		return strings.TrimRight(sb.String(), "\x00")
	}
	return strings.TrimRight(decode8(b, cpid), "\x00")
}

// decode8 honours a code page this reader supports, because the same bytes can
// be valid UTF-8 and valid text in that page. Only a missing or unsupported
// page falls back to UTF-8, and then to Latin-1.
func decode8(b []byte, cpid int) string {
	if s, ok := decodeCodepage(b, cpid); ok {
		return s
	}
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	sb.Grow(2 * len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}
