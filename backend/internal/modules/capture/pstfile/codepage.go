// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
)

const iso2022jp = "iso-2022-jp"

// webCodepages maps a Windows code page id to a WHATWG encoding name. It covers
// Windows 874 and 1250 to 1258, ISO 8859 parts 2 to 9 and 13 to 16, KOI8-R/U
// and Mac Roman. East Asia gets Shift-JIS, GBK, Korean and Big5 plus the EUC,
// ISO-2022-JP (not 50222, whose shift codes it cannot read) and GB18030 labels.
var webCodepages = map[int]string{
	874: "windows-874", 1250: "windows-1250", 1251: "windows-1251",
	1252: "windows-1252", 1253: "windows-1253", 1254: "windows-1254",
	1255: "windows-1255", 1256: "windows-1256", 1257: "windows-1257",
	1258: "windows-1258",
	932:  "shift_jis", 936: "gbk", 949: "euc-kr", 950: "big5",
	20932: "euc-jp", 51932: "euc-jp", 50220: iso2022jp,
	50221: iso2022jp, 51936: "gbk",
	51949: "euc-kr", 54936: "gb18030",
	20866: "koi8-r", 21866: "koi8-u", 10000: "macintosh",
	28592: "iso-8859-2", 28593: "iso-8859-3", 28594: "iso-8859-4",
	28595: "iso-8859-5", 28596: "iso-8859-6", 28597: "iso-8859-7",
	28598: "iso-8859-8", 28599: "iso-8859-9", 28603: "iso-8859-13",
	28604: "iso-8859-14", 28605: "iso-8859-15", 28606: "iso-8859-16",
}

// dosCodepages are the OEM pages and true Latin-1 that the web names leave out.
// UTF-8 is tried by the caller. UTF-7 has no decoder in the dependency, so it
// falls back like any unknown page.
var dosCodepages = map[int]encoding.Encoding{
	437: charmap.CodePage437, 850: charmap.CodePage850,
	852: charmap.CodePage852, 866: charmap.CodePage866,
	28591: charmap.ISO8859_1,
}

// decodeCodepage decodes 8-bit text for the code pages listed above. It
// reports false for any other code page so the caller falls back to UTF-8 or
// Latin-1 instead of guessing.
func decodeCodepage(b []byte, cpid int) (string, bool) {
	enc, ok := dosCodepages[cpid]
	if !ok {
		name, known := webCodepages[cpid]
		if !known {
			return "", false
		}
		var err error
		if enc, err = htmlindex.Get(name); err != nil {
			return "", false
		}
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return "", false
	}
	return string(out), true
}

// statefulRawFactor is how much longer escape sequences make a raw ISO-2022-JP
// string than its text. The memory budget still caps the read.
const statefulRawFactor = 8

// statefulCodepage reports pages whose raw bytes can far outnumber the text.
func statefulCodepage(cpid int) bool { return cpid == 50220 || cpid == 50221 }
