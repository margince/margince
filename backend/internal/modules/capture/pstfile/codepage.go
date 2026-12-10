// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"fmt"

	"golang.org/x/text/encoding/htmlindex"
)

// decodeCodepage decodes 8-bit text for the Windows code pages and ISO 8859
// parts that mail uses. It reports false for any other code page so the
// caller falls back to Latin-1 instead of guessing.
func decodeCodepage(b []byte, cpid int) (string, bool) {
	name := ""
	switch {
	case cpid >= 1250 && cpid <= 1258:
		name = fmt.Sprintf("windows-%d", cpid)
	case cpid >= 28592 && cpid <= 28599:
		name = fmt.Sprintf("iso-8859-%d", cpid-28590)
	case cpid == 932:
		name = "shift_jis"
	case cpid == 936:
		name = "gbk"
	case cpid == 949:
		name = "euc-kr"
	case cpid == 950:
		name = "big5"
	case cpid == 20866:
		name = "koi8-r"
	default:
		return "", false
	}
	enc, err := htmlindex.Get(name)
	if err != nil {
		return "", false
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return "", false
	}
	return string(out), true
}
