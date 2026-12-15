// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"context"
	"errors"
	"testing"
)

// A flipped entry byte keeps the page type and layout, so only the page
// checksum can tell it from an intact page. The shared tree ends the walk.
func TestACorruptedBTreePageFailsItsChecksum(t *testing.T) {
	data := buildPST(fixtureTree(), wopts{})
	r := openFile(t, data, Limits{})
	data[r.hdr.nbt.ib+3] ^= 0x01
	clear(r.pages)
	err := r.Walk(context.Background(), nil, func(Message) error { return nil })
	if !errors.Is(err, ErrDamaged) {
		t.Errorf("err = %v, want ErrDamaged", err)
	}
}
