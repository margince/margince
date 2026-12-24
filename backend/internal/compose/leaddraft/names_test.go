// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package leaddraft_test

import (
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/leaddraft"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// The register comes from the thread, because a lead stores none.
func TestALeadDraftNeverGreetsATitleAsAFirstName(t *testing.T) {
	t.Parallel()
	const (
		duThread  = "Hallo, danke für deine Nachricht. Kannst du mir bitte das Angebot schicken? Ich freue mich auf dich."
		sieThread = "Guten Tag, vielen Dank für Ihre Nachricht. Können Sie mir bitte das Angebot schicken?"
	)
	for _, tc := range []struct{ full, familiar, formal string }{
		{"Dr. Weiss", "Guten Tag,", "Guten Tag Dr. Weiss,"},
		{"Dr. Anne Weiss", "Hallo Anne,", "Guten Tag Dr. Anne Weiss,"},
		{"Dr. van Dijk", "Guten Tag,", "Guten Tag Dr. van Dijk,"},
		{"van Dijk", "Guten Tag,", "Guten Tag van Dijk,"},
		{"Dr. van der Meer", "Guten Tag,", "Guten Tag Dr. van der Meer,"},
		{"Mag Olsen", "Hallo Mag,", "Guten Tag Mag Olsen,"},
		{"Dr. Anna Maria Weber", "Hallo Anna Maria Weber,", "Guten Tag Dr. Anna Maria Weber,"},
		{"Lê Thị Mai", "Hallo Lê Thị Mai,", "Hallo Lê Thị Mai,"},
	} {
		for thread, want := range map[string]string{duThread: tc.familiar, sieThread: tc.formal} {
			inbound := act("019fe7ae-0000-7000-8000-00000000000a", when.Add(-time.Hour), crmcontracts.ActivityDirectionInbound, "Angebot", thread)
			draft, _, err := leaddraft.NewService(
				&leadReader{lead: lead(func(l *crmcontracts.Lead) { l.FullName = &tc.full })},
				&correspondence{rows: []crmcontracts.Activity{inbound}}, nil,
			).WithEnvelope(draftfloor.NewResolver().SetClock(func() time.Time { return when })).Draft(humanCtx(), someLead, leaddraft.Request{})
			if err != nil {
				t.Fatalf("drafting: %v", err)
			}
			if got, _, _ := strings.Cut(draft.Body, "\n"); got != want {
				t.Errorf("%q answering %q: opens %q, want %q", tc.full, thread, got, want)
			}
		}
	}
}
