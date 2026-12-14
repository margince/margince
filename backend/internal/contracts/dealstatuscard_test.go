// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package crmcontracts

import (
	"reflect"
	"testing"
)

func TestDealStatusCardMatchesReading(t *testing.T) {
	card, reading := reflect.TypeFor[DealStatusCard](), reflect.TypeFor[DealStatusReading]()
	for f := range reading.Fields() {
		if f.Name == "HomeRow" {
			continue
		}
		c, ok := card.FieldByName(f.Name)
		if !ok || c.Type != f.Type || c.Tag != f.Tag {
			t.Errorf("DealStatusCard.%s differs from DealStatusReading.%s", f.Name, f.Name)
		}
	}
	if card.NumField() != reading.NumField()-1 {
		t.Errorf("DealStatusCard has %d fields, want %d", card.NumField(), reading.NumField()-1)
	}
}
