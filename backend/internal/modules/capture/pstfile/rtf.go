// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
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
				return out, nil
			}
			off, n := int(src[i])<<4|int(src[i+1])>>4, int(src[i+1]&15)+2
			i += 2
			if off == pos { // end marker
				return out, nil
			}
			for ; n > 0 && int64(len(out)) < raw; n-- {
				put(dict[off])
				off = (off + 1) & 4095
			}
		}
	}
	return out, nil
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
}

// rtfText converts RTF to text. For RTF that wraps an HTML body (\fromhtml) it
// returns that HTML and true. It is a small reader, not a full RTF engine, and
// keeps no layout beyond line and tab breaks.
func rtfText(b []byte, cpid int) (string, bool) {
	fromHTML := strings.Contains(string(b), "\\fromhtml")
	var out strings.Builder
	var pend []byte // 8-bit characters waiting for their code page
	flush := func() {
		if len(pend) > 0 {
			out.WriteString(decode8(pend, cpid))
			pend = pend[:0]
		}
	}
	cur := rtfState{uc: 1}
	var stack []rtfState
	drop := 0 // fallback characters still to skip after \u
	emit := func(c byte) {
		if drop > 0 {
			drop--
		} else if !cur.skip && !(fromHTML && cur.htmlrtf) {
			pend = append(pend, c)
		}
	}
	for i := 0; i < len(b); i++ {
		switch c := b[i]; c {
		case '{':
			if len(stack) >= rtfMaxDepth {
				flush()
				return tidyRTF(out.String()), fromHTML
			}
			stack = append(stack, cur)
		case '}':
			if len(stack) > 0 {
				cur, stack = stack[len(stack)-1], stack[:len(stack)-1]
			}
		case '\r', '\n':
		case '\\':
			i++
			if i >= len(b) {
				break
			}
			switch c = b[i]; {
			case c == '\'':
				if i+2 < len(b) {
					if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
						emit(byte(v))
						i += 2
					}
				}
			case c == '*':
				// An ignorable destination is kept only as HTML source.
				j := i + 1
				if !(fromHTML && j < len(b) && b[j] == '\\' && strings.HasPrefix(string(b[j+1:min(len(b), j+9)]), "htmltag")) {
					cur.skip = true
				} else {
					cur.tag = true
				}
			case c == '\\' || c == '{' || c == '}':
				emit(c)
			case c == '~':
				emit(' ')
			case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
				j := i
				for j < len(b) && (b[j] >= 'a' && b[j] <= 'z' || b[j] >= 'A' && b[j] <= 'Z') {
					j++
				}
				word, num, hasNum := string(b[i:j]), 0, false
				k := j
				if k < len(b) && (b[k] == '-' || b[k] >= '0' && b[k] <= '9') {
					for k++; k < len(b) && b[k] >= '0' && b[k] <= '9'; k++ {
					}
					if n, err := strconv.Atoi(string(b[j:k])); err == nil {
						num, hasNum, j = n, true, k
					}
				}
				if j < len(b) && b[j] == ' ' {
					j++
				}
				i = j - 1
				switch {
				case word == "htmlrtf":
					cur.htmlrtf = !hasNum || num != 0
				case word == "uc":
					cur.uc = num
				case word == "u" && hasNum:
					if !cur.skip && !(fromHTML && cur.htmlrtf) && drop == 0 {
						flush()
						out.WriteRune(rune(uint16(num)))
					}
					drop = cur.uc
				case rtfSkipped[strings.ToLower(word)] && !(fromHTML && cur.tag):
					cur.skip = true
				case word == "par" || word == "line" || word == "row":
					if !cur.skip && !(fromHTML && cur.htmlrtf) {
						flush()
						out.WriteByte('\n')
					}
				case word == "tab":
					emit('\t')
				}
			}
		default:
			emit(c)
		}
	}
	flush()
	return tidyRTF(out.String()), fromHTML
}

func tidyRTF(s string) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	return strings.TrimSpace(s)
}
