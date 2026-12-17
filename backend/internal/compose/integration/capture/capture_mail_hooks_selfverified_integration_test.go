// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/pkg/extension"
)

// A deal hook names a deal of a company the mail has nothing to do with. Core
// refuses it, unless the unit says it found the deal through its own reference.
//
//testdb:serial registers the composed extension set, which the capture sink reads process-wide
func TestASelfVerifiedDealAnswerSkipsTheCompanyReachCheck(t *testing.T) {
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	acme := w.deal(t, "Acme rollout")
	elsewhere := w.at(t, "Beta").deal(t, "Beta rollout")
	for i, selfVerified := range []bool{false, true} {
		registerMailHooks(t, extension.MailHooks{Reasons: []string{"own_ref"}, Deal: func(_ context.Context, _ extension.MailView, _ extension.MailDeal) (extension.MailDeal, error) {
			return extension.MailDeal{Outcome: "linked", Deal: elsewhere.String(), Reason: "own_ref", SelfVerified: selfVerified}, nil
		}})
		id := []string{"selfv1@acme.example", "selfv2@acme.example"}[i]
		env.sync(t, mailFrom("alice@acme.example", id, "", "hello"))
		if selfVerified {
			wantDeals(t, e, id, elsewhere)
			wantFiling(t, e, activityOf(t, e, id), "changed", "own_ref")
		} else {
			wantDeals(t, e, id, acme)
			wantFiling(t, e, activityOf(t, e, id), "ignored", "own_ref")
		}
	}
}

// A self-verified answer skips only the reach check. An archived deal is not
// open, so it is still refused.
//
//testdb:serial registers the composed extension set, which the capture sink reads process-wide
func TestASelfVerifiedDealAnswerCannotNameAnArchivedDeal(t *testing.T) {
	env := newCaptureEnv(t)
	e := env.e
	w := newDealWorld(t, e)
	w.employee(t, "alice@acme.example", w.customer)
	only := w.deal(t, "Acme rollout")
	retired := w.at(t, "Beta").deal(t, "Beta retired")
	if _, err := w.store.ArchiveDeal(archiver(w), ids.From[ids.DealKind](retired), nil); err != nil {
		t.Fatalf("archiving the deal: %v", err)
	}
	registerMailHooks(t, extension.MailHooks{Reasons: []string{"own_ref"}, Deal: func(_ context.Context, _ extension.MailView, _ extension.MailDeal) (extension.MailDeal, error) {
		return extension.MailDeal{Outcome: "linked", Deal: retired.String(), Reason: "own_ref", SelfVerified: true}, nil
	}})
	env.sync(t, mailFrom("alice@acme.example", "selfv3@acme.example", "", "hello"))
	wantDeals(t, e, "selfv3@acme.example", only)
	wantFiling(t, e, activityOf(t, e, "selfv3@acme.example"), "ignored", "own_ref")
}
