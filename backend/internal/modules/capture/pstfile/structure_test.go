// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

// heapPage lays out one heap page from its allocations: the 12 byte header,
// the allocations back to back, then the page map that bounds them.
func heapPage(allocs ...[]byte) []byte {
	page := make([]byte, 12)
	page[2], page[3] = heapSig, sigPC
	offs := []uint16{12}
	for _, a := range allocs {
		page = append(page, a...)
		offs = append(offs, uint16(len(page)))
	}
	binary.LittleEndian.PutUint16(page[0:], uint16(len(page)))
	page = binary.LittleEndian.AppendUint16(page, uint16(len(allocs)))
	page = binary.LittleEndian.AppendUint16(page, 0)
	for _, o := range offs {
		page = binary.LittleEndian.AppendUint16(page, o)
	}
	return page
}

// heapOf is a heap whose first page is already cached, so no file is read.
func heapOf(page []byte) *heap {
	return &heap{d: &dataTree{leaves: []uint64{1}}, cache: map[int][]byte{0: page}}
}

func hid(index int) uint32 { return uint32(index) << 5 }

func bthHeader(key, ent, levels byte, root uint32) []byte {
	return binary.LittleEndian.AppendUint32([]byte{sigBTH, key, ent, levels}, root)
}

func TestAHeapIdThatPointsNowhereIsDamaged(t *testing.T) {
	h := heapOf(heapPage([]byte("abcd")))
	if got, err := h.item(hid(1)); err != nil || string(got) != "abcd" {
		t.Fatalf("item = %q, %v", got, err)
	}
	for name, id := range map[string]uint32{
		"a type bit set":       hid(1) | 1,
		"index zero":           0,
		"beyond the page map":  hid(5),
		"a block of the node":  hid(1) | 3<<16,
		"an index above 2047+": 0x7FF<<5 | hid(1),
	} {
		if _, err := h.item(id); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAHeapPageWithABrokenMapIsDamaged(t *testing.T) {
	good := heapPage([]byte("abcd"))
	short := []byte{1}
	mapOutside := append([]byte(nil), good...)
	binary.LittleEndian.PutUint16(mapOutside, 0xFFF0)
	backwards := append([]byte(nil), good...)
	pm := le16(backwards)
	binary.LittleEndian.PutUint16(backwards[pm+4:], 40) // allocation 1 starts after it ends
	pastMap := append([]byte(nil), good...)
	binary.LittleEndian.PutUint16(pastMap[pm+6:], uint16(pm+9)) // allocation 1 ends past the map
	for name, page := range map[string]([]byte){"too short": short, "map outside": mapOutside, "start after end": backwards, "end past map": pastMap} {
		if _, err := heapOf(page).item(hid(1)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := openHeap(&dataTree{}, sigPC); !errors.Is(err, ErrDamaged) {
		t.Errorf("a node with no data: err = %v", err)
	}
}

func collectBTH(h *heap, root uint32, limit int) (n int, err error) {
	err = h.bthWalk(root, 2, 2, limit, func(_, _ []byte) error { n++; return nil })
	return n, err
}

func TestBTHWalkRefusesWhatDoesNotMatchItsHeader(t *testing.T) {
	leaf := []byte{1, 0, 9, 9, 2, 0, 8, 8}
	hdr := func(key, ent, levels byte, root uint32) *heap {
		return heapOf(heapPage(bthHeader(key, ent, levels, root), leaf))
	}
	if n, err := collectBTH(hdr(2, 2, 0, hid(2)), hid(1), 10); err != nil || n != 2 {
		t.Fatalf("a good table: %d records, %v", n, err)
	}
	for name, h := range map[string]*heap{
		"another key size":   hdr(3, 2, 0, hid(2)),
		"another entry size": hdr(2, 3, 0, hid(2)),
		"too many levels":    hdr(2, 2, maxBTHLevels+1, hid(2)),
		"not a BTH":          heapOf(heapPage([]byte{0, 2, 2, 0, 0, 0, 0, 0})),
	} {
		if _, err := collectBTH(h, hid(1), 10); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := collectBTH(hdr(2, 2, 0, hid(2)), hid(9), 10); !errors.Is(err, ErrDamaged) {
		t.Errorf("a header that is no allocation: err = %v", err)
	}
	if n, err := collectBTH(hdr(2, 2, 0, 0), hid(1), 10); err != nil || n != 0 {
		t.Errorf("an empty table: %d records, %v", n, err)
	}
	if _, err := collectBTH(hdr(2, 2, 0, hid(9)), hid(1), 10); !errors.Is(err, ErrDamaged) {
		t.Errorf("a root that is no allocation: err = %v", err)
	}
	if _, err := collectBTH(hdr(2, 2, 0, hid(2)), hid(1), 1); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a record over the limit: err = %v", err)
	}
	stop := errors.New("stop")
	if err := hdr(2, 2, 0, hid(2)).bthWalk(hid(1), 2, 2, 10, func(_, _ []byte) error { return stop }); !errors.Is(err, stop) {
		t.Errorf("a callback error must end the walk: %v", err)
	}
}

func TestBTHWalkAcceptsPaddingButNotACutOffRecord(t *testing.T) {
	padded := []byte{1, 0, 9, 9, 0, 0}
	cut := []byte{1, 0, 9, 9, 7, 0}
	if n, err := collectBTH(heapOf(heapPage(bthHeader(2, 2, 0, hid(2)), padded)), hid(1), 10); err != nil || n != 1 {
		t.Errorf("zero padding: %d records, %v", n, err)
	}
	if _, err := collectBTH(heapOf(heapPage(bthHeader(2, 2, 0, hid(2)), cut)), hid(1), 10); !errors.Is(err, ErrDamaged) {
		t.Errorf("a partial record: err = %v", err)
	}
}

func TestBTHWalkFollowsAnIndexAndBoundsItsWork(t *testing.T) {
	leaf := []byte{1, 0, 9, 9}
	entry := func(to uint32) []byte { return binary.LittleEndian.AppendUint32([]byte{1, 0}, to) }
	h := heapOf(heapPage(bthHeader(2, 2, 1, hid(3)), leaf, entry(hid(2))))
	if n, err := collectBTH(h, hid(1), 10); err != nil || n != 1 {
		t.Errorf("one index level: %d records, %v", n, err)
	}
	// 300 entries that all name the same 300-entry node reach 90,000 index entries.
	level1 := bytes.Repeat(entry(hid(2)), 300)
	level2 := bytes.Repeat(entry(hid(3)), 300)
	h = heapOf(heapPage(bthHeader(2, 2, 2, hid(4)), leaf, level1, level2))
	if _, err := collectBTH(h, hid(1), 1_000_000); !errors.Is(err, ErrTooLarge) {
		t.Errorf("an index that fans out over itself: err = %v", err)
	}
}

func TestEachSupportedCodePageDecodesItsOwnBytes(t *testing.T) {
	for cp, tc := range map[int]struct {
		in   []byte
		want string
	}{
		1250:  {[]byte{0xB9}, "ą"},
		1252:  {[]byte{0xE9}, "é"},
		1258:  {[]byte{0xE0}, "à"},
		28592: {[]byte{0xB1}, "ą"},
		28599: {[]byte{0xFD}, "ı"},
		932:   {[]byte{0x82, 0xA0}, "あ"},
		936:   {[]byte{0xC4, 0xE3}, "你"},
		949:   {[]byte{0xB0, 0xA1}, "가"},
		950:   {[]byte{0xA4, 0x40}, "一"},
		20866: {[]byte{0xC1}, "а"},
		874:   {[]byte{0xA1}, "ก"},
		1251:  {[]byte{0xE0}, "а"},
		1253:  {[]byte{0xE1}, "α"},
		1255:  {[]byte{0xE0}, "א"},
		1256:  {[]byte{0xC7}, "ا"},
		1257:  {[]byte{0xE0}, "ą"},
		10000: {[]byte{0x8E}, "é"},
		21866: {[]byte{0xA4}, "є"},
		20932: {[]byte{0xA4, 0xA2}, "あ"},
		51932: {[]byte{0xA4, 0xA2}, "あ"},
		50220: {[]byte("\x1b$B$\"\x1b(B"), "あ"},
		50221: {[]byte("\x1b$B$\"\x1b(B"), "あ"},
		51936: {[]byte{0xC4, 0xE3}, "你"},
		51949: {[]byte{0xB0, 0xA1}, "가"},
		54936: {[]byte{0x81, 0x30, 0x81, 0x30}, "\u0080"},
		28591: {[]byte{0x85}, "\u0085"},
		28593: {[]byte{0xB1}, "ħ"},
		28595: {[]byte{0xD0}, "а"},
		28597: {[]byte{0xE1}, "α"},
		28603: {[]byte{0xE0}, "ą"},
		28605: {[]byte{0xA4}, "€"},
		437:   {[]byte{0x82}, "é"},
		850:   {[]byte{0x82}, "é"},
		852:   {[]byte{0xA5}, "ą"},
		866:   {[]byte{0xA0}, "а"},
	} {
		if got, ok := decodeCodepage(tc.in, cp); !ok || got != tc.want {
			t.Errorf("code page %d: %q, %v, want %q", cp, got, ok, tc.want)
		}
	}
	for _, cp := range []int{0, 50222, 65000, 65001, 1259, 20127} {
		if _, ok := decodeCodepage([]byte{0xE9}, cp); ok {
			t.Errorf("code page %d is not supported and must say so", cp)
		}
	}
}

func TestTextDecodingKeepsSurrogatePairsAndFallsBackToLatin1(t *testing.T) {
	smile := []byte{0x3D, 0xD8, 0x00, 0xDE, 'a', 0, 0, 0} // U+1F600, "a", then a terminator
	if got := decodeText(ptUnicode, smile, 0); got != "😀a" {
		t.Errorf("UTF-16 = %q", got)
	}
	if got := decodeText(ptUnicode, []byte{0x3D, 0xD8}, 0); got == "" {
		t.Error("a lone surrogate at the end must still be read")
	}
	if got := decodeText(ptString8, []byte{0xE9, 'x', 0}, 0); got != "éx" {
		t.Errorf("with no usable code page 8-bit text is Latin-1: %q", got)
	}
	if got := decodeText(ptString8, []byte("plain"), 0); got != "plain" {
		t.Errorf("UTF-8 stays UTF-8: %q", got)
	}
}

func TestFiletimeReadsOnlyPlausibleTimes(t *testing.T) {
	ticks := func(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }
	want := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if got := filetime(ticks(uint64(want.Unix()+11644473600) * 10_000_000)); !got.Equal(want) {
		t.Errorf("filetime = %v", got)
	}
	for name, b := range map[string][]byte{
		"too short": {1, 2, 3}, "zero": ticks(0), "before 1970": ticks(1_000_000_000), "after 2200": ticks(1 << 62),
	} {
		if got := filetime(b); !got.IsZero() {
			t.Errorf("%s must count as unset, got %v", name, got)
		}
	}
}

func TestADataTreeRefusesWhatItsBlocksDoNotSupport(t *testing.T) {
	r := &Reader{size: 1 << 10}
	level1 := func(entries ...uint64) []byte {
		b := []byte{1, 1, byte(len(entries)), 0, 0, 0, 0, 0}
		for _, e := range entries {
			b = binary.LittleEndian.AppendUint64(b, e)
		}
		return b
	}
	d := &dataTree{r: r}
	if err := d.collect(level1(4, 8), 1); err != nil || len(d.leaves) != 2 {
		t.Fatalf("two leaves: %v, %v", d.leaves, err)
	}
	if err := (&dataTree{r: r}).collect(level1(4|bidInternal), 1); !errors.Is(err, ErrDamaged) {
		t.Errorf("a leaf that is an internal block: err = %v", err)
	}
	if err := (&dataTree{r: r}).collect(level1(4, 8)[:12], 1); !errors.Is(err, ErrDamaged) {
		t.Errorf("a block shorter than its entry count: err = %v", err)
	}
	many := &dataTree{r: &Reader{size: 64}, leaves: make([]uint64, 3)}
	if err := many.collect(level1(4), 1); !errors.Is(err, ErrDamaged) {
		t.Errorf("more blocks than the file can hold: err = %v", err)
	}
	if _, err := (&dataTree{r: r, total: 5}).all(100); !errors.Is(err, ErrDamaged) {
		t.Errorf("sizes that do not add up: err = %v", err)
	}
	if _, err := (&dataTree{r: r}).block(0); !errors.Is(err, ErrDamaged) {
		t.Errorf("a block outside the node: err = %v", err)
	}
}

func TestReadAtRefusesWhatLiesOutsideOrBeyondTheFile(t *testing.T) {
	r := &Reader{ra: bytes.NewReader([]byte{1, 2, 3, 4}), size: 100}
	for name, args := range map[string][2]int{"before the start": {-1, 2}, "past the end": {99, 2}, "a negative size": {0, -1}} {
		if _, err := r.readAt(int64(args[0]), args[1], name); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := r.readAt(0, 10, "a file shorter than its header says"); err == nil || errors.Is(err, ErrDamaged) {
		t.Errorf("a short read is an I/O error, not damage: %v", err)
	}
	if got, err := r.readAt(1, 2, "inside"); err != nil || !bytes.Equal(got, []byte{2, 3}) {
		t.Errorf("readAt = %v, %v", got, err)
	}
}

// A damaged row after the wanted ones must not fail a walk that stops first.
func TestEachFromLimitStopsBeforeReadingADamagedRow(t *testing.T) {
	tab := &tc{rowSize: 4, inHeap: make([]byte, 4), rows: []rowRef{{id: 1, index: 0}, {id: 2, index: 99}}}
	n := 0
	count := func(uint32, []byte) error { n++; return nil }
	if err := tab.eachFrom(0, 1, count); err != nil || n != 1 {
		t.Fatalf("limit 1: %d rows, err %v", n, err)
	}
	if err := tab.eachFrom(0, 2, count); !errors.Is(err, ErrDamaged) {
		t.Errorf("a wanted damaged row must still be refused: %v", err)
	}
}
