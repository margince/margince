// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/recordkinds"
	"github.com/margince/margince/backend/pkg/extension"
)

// The table stores a unit's kind under its object name, and a screen opens only
// the wire name, so a notice about such a record must go out under the wire name.
func TestANoticeAboutAnExtensionRecordGoesOutUnderItsWireName(t *testing.T) {
	recordkinds.Reset()
	t.Cleanup(recordkinds.Reset)
	recordkinds.Register("demo-unit", []extension.RecordKindDeclaration{{
		Kind: "ticket", DisplayName: "Ticket", Table: "ext_demo_unit_ticket",
		Fields:     []extension.RecordKindField{{Name: "code", Label: "Code"}},
		NaturalKey: []string{"code"},
	}})

	cases := map[string]string{
		"ext_demo_unit_ticket": "ext:demo-unit:ticket", // stored form of a declared kind
		"ext:demo-unit:ticket": "ext:demo-unit:ticket", // already the wire form
		"ext_other_ticket":     "ext_other_ticket",     // no unit declared it
		"deal":                 "deal",
		"approval":             "approval",
	}
	for stored, want := range cases {
		if got := wireTargetType(stored); got != want {
			t.Errorf("wireTargetType(%q) = %q, want %q", stored, got, want)
		}
	}
}
