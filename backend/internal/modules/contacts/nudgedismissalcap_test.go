// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestABulkDismissalNamesBetweenOneAndFiftyContacts(t *testing.T) {
	store := &Store{clock: func() time.Time { return clocktest.Now(t) }}
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, UserID: ids.NewV7(),
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"contact": {Read: true}}},
	})
	named := func(n int) []ids.ContactID {
		out := make([]ids.ContactID, n)
		for i := range out {
			out[i] = ids.New[ids.ContactKind]()
		}
		return out
	}

	for _, n := range []int{0, maxNudgeDismissals + 1} {
		err := store.DismissRelationshipNudges(ctx, named(n), NudgeSpan{Days: 1})
		refused, ok := errors.AsType[*httperr.DetailedError](err)
		if !ok || refused.Status != http.StatusUnprocessableEntity || len(refused.Fields) != 1 ||
			refused.Fields[0].Field != "contact_ids" || refused.Fields[0].Code != "out_of_range" {
			t.Errorf("%d contacts answered %v, want 422 out_of_range on contact_ids", n, err)
		}
	}
	// A full list passes the size check and reaches the span check.
	err := store.DismissRelationshipNudges(ctx, named(maxNudgeDismissals), NudgeSpan{})
	if _, ok := errors.AsType[*NudgeDaysError](err); !ok {
		t.Errorf("%d contacts answered %v, want the span refusal", maxNudgeDismissals, err)
	}
}
