// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package partslim

import (
	"bytes"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"testing"
)

// locateEncoded answers what counting each folded candidate answers: the first
// width and line ending found once, as the folded text itself, or not located.
func TestLocatingAPartAgreesWithCountingEachFoldedCandidate(t *testing.T) {
	body := make([]byte, 700)
	for i := range body {
		body[i] = byte(i*31 + 7)
	}
	b64 := []byte(base64.StdEncoding.EncodeToString(body))
	fold := func(width int, eol string) []byte { return wrapBase64WithEOL(b64, width, []byte(eol)) }
	broken := bytes.Replace(fold(76, "\r\n"), []byte("\r\n"), []byte("\r\r"), 1)
	for name, raw := range map[string][]byte{
		"once at 76 with CRLF":      concat([]byte("head\r\n\r\n"), fold(76, "\r\n"), []byte("\r\n--b--")),
		"once at 72 with CRLF":      concat([]byte("head\r\n\r\n"), fold(72, "\r\n")),
		"once at 64 with LF":        concat([]byte("head\n\n"), fold(64, "\n"), []byte("\n")),
		"twice":                     concat(fold(76, "\r\n"), []byte("\r\n"), fold(76, "\r\n")),
		"one line break is damaged": concat([]byte("x"), broken),
		"cut short":                 fold(76, "\r\n")[:500],
		"unwrapped":                 concat([]byte("<"), b64, []byte(">")),
	} {
		var want []byte
		var wantWidth int
	search:
		for _, width := range candidateWraps {
			for _, eol := range []string{"\r\n", "\n"} {
				if bytes.Count(raw, fold(width, eol)) == 1 {
					want, wantWidth = fold(width, eol), width
					break search
				}
			}
		}
		located, err := locateEncoded(raw, body, 1)
		got, width := located.encoded, located.width
		if (err == nil) != (want != nil) || !bytes.Equal(got, want) || (want != nil && width != wantWidth) {
			t.Errorf("%s: located %d bytes at width %d (err %v), counting finds %d bytes at width %d", name, len(got), width, err, len(want), wantWidth)
		}
	}
}

func TestOccurrencesAgreesWithCountingEachOne(t *testing.T) {
	var long []byte
	for i := range 3000 {
		long = strconv.AppendInt(long, int64(i), 10)
	}
	for name, tc := range map[string]struct {
		text, wanted []byte
		at           []int
	}{
		"none":                  {[]byte("abc"), []byte("d"), nil},
		"longer than the text":  {[]byte("abc"), []byte("abcd"), nil},
		"at the start and end":  {[]byte("ab--ab"), []byte("ab"), []int{0, 4}},
		"no overlaps":           {[]byte("aaaaa"), []byte("aa"), []int{0, 2}},
		"long, twice":           {concat(long, []byte("-"), long), long, []int{0, len(long) + 1}},
		"long, its end differs": {concat(long[:len(long)-1], []byte("-"), long), long, []int{len(long)}},
		"nothing wanted":        {[]byte("abc"), nil, nil},
	} {
		if at, settled := occurrences(tc.text, tc.wanted, 5); !settled || !slices.Equal(at, tc.at) {
			t.Errorf("%s: found %v, settled %v, want %v", name, at, settled, tc.at)
		}
	}
	if at, _ := occurrences([]byte("aaaa"), []byte("a"), 2); len(at) != 2 {
		t.Errorf("found %d, want the first two only", len(at))
	}
}

// A search that keeps nearly matching is given up, and nothing is cut on a guess.
func TestASearchAmongNearMatchesIsGivenUp(t *testing.T) {
	body := concat(make([]byte, 300_000), []byte{1})
	run := wrapBase64WithEOL([]byte(base64.StdEncoding.EncodeToString(make([]byte, 600_000))), 76, []byte("\r\n"))
	raw := concat([]byte("Subject: x\r\nContent-Transfer-Encoding: base64\r\n\r\n"), run)
	if _, settled := occurrences(run, wrapBase64WithEOL([]byte(base64.StdEncoding.EncodeToString(body)), 76, []byte("\r\n")), 1); settled {
		t.Error("a search that compares the text hundreds of times over was carried to its end")
	}
	if _, err := locateEncoded(raw, body, 1); !errors.Is(err, ErrPartNotLocated) {
		t.Errorf("locating answered %v, want ErrPartNotLocated", err)
	}
	if out, whole := WithholdParts(raw, []WithheldPart{{Ordinal: 1, Body: body}}); whole || bytes.Contains(out, run[:100]) {
		t.Error("a part that was not located must leave only the message's headers")
	}
}
