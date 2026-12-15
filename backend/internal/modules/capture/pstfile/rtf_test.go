// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

// compressRTF builds an LZFu stream out of literals only, which any decoder
// must accept, and closes it with the end marker.
func compressRTF(rtf string) []byte {
	var body []byte
	pos := len(rtfDictInit)
	data := []byte(rtf)
	for len(data) > 0 {
		n := min(8, len(data))
		body = append(body, 0)
		body = append(body, data[:n]...)
		data, pos = data[n:], (pos+n)&4095
	}
	body = append(body, 1, byte(pos>>4), byte(pos&15<<4)) // flag bit 0 set: end reference
	h := make([]byte, 16)
	binary.LittleEndian.PutUint32(h, uint32(len(body)+12))
	binary.LittleEndian.PutUint32(h[4:], uint32(len(rtf)))
	binary.LittleEndian.PutUint32(h[8:], rtfMagicLZFu)
	return append(h, body...)
}

func TestRTFDictionaryLength(t *testing.T) {
	if len(rtfDictInit) != 207 {
		t.Fatalf("dictionary is %d bytes, want 207", len(rtfDictInit))
	}
}

func TestRTFDecompressReferencesAndMELA(t *testing.T) {
	// Spec example: a reference into the initial dictionary yields "{\rtf1\ansi\mac\deff0\deftab720".
	h := make([]byte, 16)
	binary.LittleEndian.PutUint32(h[4:], 7)
	binary.LittleEndian.PutUint32(h[8:], rtfMagicLZFu)
	// flags 0b01: first item literal 'x', second a 6-byte copy from dictionary offset 0.
	src := append(append([]byte{}, h...), 0x02, 'x', 0x00, 0x04, byte(207>>4), byte(207&15<<4))
	got, err := rtfDecompress(src, 100)
	if err != nil || string(got) != "x{\\rtf1" {
		t.Fatalf("got %q err %v", got, err)
	}
	mela := append(append([]byte{}, h...), []byte("plain")...)
	binary.LittleEndian.PutUint32(mela[4:], 5)
	binary.LittleEndian.PutUint32(mela[8:], rtfMagicMELA)
	if got, err := rtfDecompress(mela, 100); err != nil || string(got) != "plain" {
		t.Fatalf("MELA: %q %v", got, err)
	}
	if _, err := rtfDecompress(compressRTF(strings.Repeat("a", 50)), 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized raw size must be refused, got %v", err)
	}
	if _, err := rtfDecompress(h[:8], 100); !errors.Is(err, ErrDamaged) {
		t.Fatalf("truncated header must be damaged, got %v", err)
	}
}

func TestRTFText(t *testing.T) {
	plain, isHTML := rtfText([]byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\*\generator X;}\pard Hi \b there\b0 \'e9`+"\\u"+`8364? \{ok\}\par Next\tab end}`), 1252)
	if isHTML || plain != "Hi thereé\u20ac {ok}\nNext\tend" {
		t.Fatalf("got %q html=%v", plain, isHTML)
	}
	html, isHTML := rtfText([]byte(`{\rtf1\ansi\fromhtml1 {\*\htmltag64 <p>}\htmlrtf {\htmlrtf0 Hello {\*\htmltag84 &amp;} \htmlrtf \par\htmlrtf0 world{\*\htmltag72 </p>}}`), 1252)
	if !isHTML || html != "<p>Hello &amp; world</p>" {
		t.Fatalf("got %q html=%v", html, isHTML)
	}
}

func TestRTFTextHonoursOwnCodePage(t *testing.T) {
	// 0xE9 is e-acute in code page 1252 and Cyrillic i-kratkoe in 1251.
	got, _ := rtfText([]byte(`{\rtf1\ansi\ansicpg1251 \'e9}`), 1252)
	if got != "й" {
		t.Fatalf("ansicpg must win over the message code page, got %q", got)
	}
	got, _ = rtfText([]byte(`{\rtf1\ansi{\fonttbl{\f0\fcharset0 Arial;}{\f1\fcharset204 Arial;}}\f0 \'e9 \f1 \'e9 {\f0 \'e9}}`), 1252)
	if got != "é й é" {
		t.Fatalf("font charset must pick the code page per run, got %q", got)
	}
}

func TestRTFTextFontCodePageEdges(t *testing.T) {
	tbl := `{\fonttbl{\f0\fcharset204 Arial;}{\f1\fcharset0 Arial;}}`
	for name, c := range map[string]struct{ rtf, want string }{
		"default font": {`{\rtf1\ansi\ansicpg1252\deff0` + tbl + `\'e9}`, "й"},
		"htmltag":      {`{\rtf1\ansi\ansicpg1252\fromhtml1` + tbl + `\f0 {\*\htmltag64 \'e9}\'e9}`, "éй"},
		"plain":        {`{\rtf1\ansi\ansicpg1252\deff1` + tbl + `\f0 \'e9\plain \'e9}`, "йé"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, _ := rtfText([]byte(c.rtf), 1252); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestCompressedRTFOnlyBodiesImport(t *testing.T) {
	rtf := `{\rtf1\ansi\deff0{\fonttbl{\f0 Arial;}}\pard Quarterly numbers attached.\par}`
	html := `{\rtf1\ansi\fromhtml1 {\*\htmltag64 <p>}\htmlrtf {\htmlrtf0 Rich body{\*\htmltag72 </p>}}}`
	for name, c := range map[string]struct{ rtf, want string }{
		"plain rtf": {rtf, "Quarterly numbers attached."},
		"html rtf":  {html, "<p>Rich body</p>"},
	} {
		t.Run(name, func(t *testing.T) {
			m := &wmsg{subject: "S", id: "<r@example.test>", rtf: compressRTF(c.rtf)}
			mime, err := walkOne(t, m, Limits{})
			if err != nil || !strings.Contains(string(mime), c.want) {
				t.Fatalf("body missing %q in %q (err %v)", c.want, mime, err)
			}
		})
	}
}
