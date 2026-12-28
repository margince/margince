// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package partslim_test

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/partslim"
)

// Lines that look like stanza fields are sender-written text, so reading them
// costs in proportion to the message. Allocation stands in for time.
func TestScanningLookAlikeFieldsCostsInProportionToTheMessage(t *testing.T) {
	field := partslim.PartStoredHeader + ": x"
	for name, text := range map[string]string{
		"one field per line":       strings.Repeat(field+"\r\n", 2000),
		"many mentions in a field": strings.Repeat(field+" ", 2000) + "\r\n",
	} {
		raw := []byte("Content-Type: text/plain\r\n\r\n" + text)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		slimmed := partslim.IsSlimmed(raw)
		runtime.ReadMemStats(&after)
		if slimmed {
			t.Errorf("%s: read as slimmed", name)
		}
		if spent := after.TotalAlloc - before.TotalAlloc; spent > uint64(50*len(raw)) {
			t.Errorf("%s: scanning %d bytes allocated %d", name, len(raw), spent)
		}
	}
}

func TestAStanzaStillRestoresBesideLookAlikeFields(t *testing.T) {
	body := bytes.Repeat([]byte("attached bytes "), 40)
	lookAlikes := strings.Repeat(partslim.PartStoredHeader+": x\r\n", 20)
	raw := []byte("Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\n" + lookAlikes +
		"--b\r\nContent-Type: application/pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		wrap76(body) + "\r\n--b--\r\n")
	slim, count, err := partslim.StripStoredParts(raw, []partslim.StoredPart{storedPart(2, body)})
	if err != nil || count != 1 {
		t.Fatalf("strip = (%d, %v), want one part", count, err)
	}
	restored, err := partslim.RestoreStoredParts(slim, func(partslim.PartRef) ([]byte, error) { return body, nil })
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, raw) {
		t.Errorf("restore was not byte-exact: %d bytes vs %d", len(restored), len(raw))
	}
}
