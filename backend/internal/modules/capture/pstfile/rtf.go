// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// propRTFCompressed is PidTagRtfCompressed, the body of a message whose only
// text is RTF.
const propRTFCompressed = 0x1009

const (
	rtfMagicLZFu = 0x75465a4c // compressed with the MS-OXRTFCP dictionary
	rtfMagicMELA = 0x414c454d // stored uncompressed
	rtfDictInit  = "{\\rtf1\\ansi\\mac\\deff0\\deftab720{\\fonttbl;}{\\f0\\fnil \\froman \\fswiss \\fmodern \\fscript \\fdecor MS Sans SerifSymbolArial" +
		"Times New RomanCourier{\\colortbl\\red0\\green0\\blue0\r\n\\par \\pard\\plain\\f0\\fs20\\b\\i\\u\\tab\\tx"
	rtfMaxDepth = 256
)

// rtfDecompress undoes MS-OXRTFCP compression. The declared raw size must fit
// within limit, so a forged header cannot ask for a large buffer.
func rtfDecompress(b []byte, limit int64) ([]byte, error) {
	if len(b) < 16 {
		return nil, fmt.Errorf("%w: compressed RTF header is truncated", ErrDamaged)
	}
	raw := int64(binary.LittleEndian.Uint32(b[4:]))
	if raw > limit {
		return nil, fmt.Errorf("%w: RTF body is over %d bytes", ErrTooLarge, limit)
	}
	src := b[16:]
	switch binary.LittleEndian.Uint32(b[8:]) {
	case rtfMagicMELA:
		return src[:min(int64(len(src)), raw)], nil
	case rtfMagicLZFu:
	default:
		return nil, fmt.Errorf("%w: unknown RTF compression type", ErrDamaged)
	}
	return lzfu(src, raw), nil
}

// lzfu runs the MS-OXRTFCP dictionary decoder until the end marker or raw bytes.
func lzfu(src []byte, raw int64) []byte {
	dict := make([]byte, 4096)
	pos := copy(dict, rtfDictInit)
	out := make([]byte, 0, raw)
	put := func(c byte) { out = append(out, c); dict[pos] = c; pos = (pos + 1) & 4095 }
	for i := 0; i < len(src) && int64(len(out)) < raw; {
		flags := src[i]
		i++
		for bit := 0; bit < 8 && i < len(src) && int64(len(out)) < raw; bit++ {
			if flags>>bit&1 == 0 {
				put(src[i])
				i++
				continue
			}
			if i+1 >= len(src) {
				return out
			}
			off, n := int(src[i])<<4|int(src[i+1])>>4, int(src[i+1]&15)+2
			i += 2
			if off == pos { // end marker
				return out
			}
			for ; n > 0 && int64(len(out)) < raw; n-- {
				put(dict[off])
				off = (off + 1) & 4095
			}
		}
	}
	return out
}

// rtfSkipped are destinations that never carry body text.
var rtfSkipped = map[string]bool{
	"fonttbl": true, "colortbl": true, "stylesheet": true, "info": true, "pict": true,
	"object": true, "header": true, "footer": true, "fldinst": true, "themedata": true,
	"datastore": true, "listtable": true, "listoverridetable": true, "generator": true,
	"filetbl": true, "revtbl": true, "rsidtbl": true, "latentstyles": true, "xmlnstbl": true,
	"colorschememapping": true, "mmathpr": true, "pgdsctbl": true, "mhtmltag": true,
}

type rtfState struct {
	skip, htmlrtf, tag bool
	uc                 int
	font               int // selected font number plus one; 0 means the default font
}

// rtfCharsetCP maps the \fcharset values of the RTF specification to Windows
// code pages. A charset not listed here (ANSI is 0) keeps the document code page.
var rtfCharsetCP = map[int]int{
	77: 10000, 128: 932, 129: 949, 134: 936, 136: 950, 161: 1253, 162: 1254, 163: 1258,
	177: 1255, 178: 1256, 186: 1257, 204: 1251, 222: 874, 238: 1250,
}

// rtfReader holds the state of one RTF to text conversion.
type rtfReader struct {
	b        []byte
	i        int
	cpid     int         // document code page: \ansicpg when written, else the message's
	fonts    map[int]int // code page per font number, from \fcharset in the font table
	deff     int         // default font number plus one, from \deff
	tblFont  int         // font being defined while reading the font table
	fromHTML bool
	out      strings.Builder
	pend     []byte // 8-bit characters waiting for their code page
	cur      rtfState
	stack    []rtfState
	drop     int // fallback characters still to skip after \u
}

// rtfText converts RTF to text. For RTF that wraps an HTML body (\fromhtml) it
// returns that HTML and true. It is a small reader, not a full RTF engine, and
// keeps no layout beyond line and tab breaks.
func rtfText(b []byte, cpid int) (string, bool) {
	r := &rtfReader{b: b, cpid: cpid, fromHTML: strings.Contains(string(b), "\\fromhtml"), cur: rtfState{uc: 1}}
	for ; r.i < len(r.b); r.i++ {
		if !r.step(r.b[r.i]) {
			break
		}
	}
	r.flush()
	return strings.TrimSpace(strings.ToValidUTF8(r.out.String(), "\uFFFD")), r.fromHTML
}

func (r *rtfReader) flush() {
	if len(r.pend) > 0 {
		r.out.WriteString(decode8(r.pend, r.codePage()))
		r.pend = r.pend[:0]
	}
}

// codePage is the one that decodes 8-bit characters at this point. HTML
// source inside an htmltag group uses the document code page, whatever font is selected.
func (r *rtfReader) codePage() int { return r.codePageOf(r.cur) }

func (r *rtfReader) codePageOf(st rtfState) int {
	font := st.font
	if font == 0 {
		font = r.deff
	}
	if cp := r.fonts[font-1]; cp != 0 && !st.tag {
		return cp
	}
	return r.cpid
}

// shown reports whether text here belongs to the result.
func (r *rtfReader) shown() bool {
	return !r.cur.skip && (!r.fromHTML || !r.cur.htmlrtf)
}

func (r *rtfReader) emit(c byte) {
	if r.drop > 0 {
		r.drop--
	} else if r.shown() {
		r.pend = append(r.pend, c)
	}
}

// step handles one byte and reports false when reading must stop.
func (r *rtfReader) step(c byte) bool {
	switch c {
	case '{':
		if len(r.stack) >= rtfMaxDepth {
			return false
		}
		r.stack = append(r.stack, r.cur)
	case '}':
		if n := len(r.stack); n > 0 {
			if r.codePageOf(r.stack[n-1]) != r.codePage() {
				r.flush()
			}
			r.cur, r.stack = r.stack[n-1], r.stack[:n-1]
		}
	case '\r', '\n':
	case '\\':
		r.i++
		if r.i < len(r.b) {
			r.control(r.b[r.i])
		}
	default:
		r.emit(c)
	}
	return true
}

func isRTFLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// control handles what follows a backslash, c being its first byte.
func (r *rtfReader) control(c byte) {
	switch {
	case c == '\'' && r.i+2 < len(r.b):
		if v, err := strconv.ParseUint(string(r.b[r.i+1:r.i+3]), 16, 8); err == nil {
			r.emit(byte(v))
			r.i += 2
		}
	case c == '*':
		// An ignorable destination is kept only as HTML source.
		rest := r.b[r.i+1:]
		if r.fromHTML && len(rest) > 8 && string(rest[:8]) == "\\htmltag" {
			r.flush()
			r.cur.tag = true
		} else {
			r.cur.skip = true
		}
	case c == '\\' || c == '{' || c == '}':
		r.emit(c)
	case c == '~':
		r.emit(' ')
	case isRTFLetter(c):
		r.word()
	}
}

// word reads a control word with its optional number and one trailing space.
func (r *rtfReader) word() {
	j := r.i
	for j < len(r.b) && isRTFLetter(r.b[j]) {
		j++
	}
	word, num, hasNum := string(r.b[r.i:j]), 0, false
	k := j
	if k < len(r.b) && (r.b[k] == '-' || r.b[k] >= '0' && r.b[k] <= '9') {
		for k++; k < len(r.b) && r.b[k] >= '0' && r.b[k] <= '9'; k++ {
		}
		if n, err := strconv.Atoi(string(r.b[j:k])); err == nil {
			num, hasNum, j = n, true, k
		}
	}
	if j < len(r.b) && r.b[j] == ' ' {
		j++
	}
	r.i = j - 1
	r.apply(word, num, hasNum)
}

// unicode writes a \\uN character, N being a signed 16-bit value, and arms the
// skip of its fallback characters.
func (r *rtfReader) unicode(n int) {
	if r.shown() && r.drop == 0 {
		r.flush()
		r.out.WriteRune(rune(n & 0xFFFF))
	}
	r.drop = r.cur.uc
}

func (r *rtfReader) apply(word string, num int, hasNum bool) {
	switch {
	case word == "htmlrtf":
		r.cur.htmlrtf = !hasNum || num != 0
	case word == "uc":
		r.cur.uc = num
	case word == "ansicpg" && hasNum && num > 0:
		r.flush()
		r.cpid = num
	case word == "fcharset" && hasNum && r.cur.skip:
		if r.fonts == nil {
			r.fonts = map[int]int{}
		}
		r.fonts[r.tblFont] = rtfCharsetCP[num]
	case word == "f" && hasNum:
		if r.cur.skip {
			r.tblFont = num
		} else {
			r.flush()
			r.cur.font = num + 1
		}
	case word == "deff" && hasNum:
		r.deff = num + 1
	case word == "plain":
		r.flush()
		r.cur.font = 0
	case word == "u" && hasNum:
		r.unicode(num)
	case rtfSkipped[strings.ToLower(word)] && (!r.fromHTML || !r.cur.tag):
		r.cur.skip = true
	case word == "par" || word == "line" || word == "row":
		if r.shown() {
			r.flush()
			r.out.WriteByte('\n')
		}
	case word == "tab":
		r.emit('\t')
	}
}
