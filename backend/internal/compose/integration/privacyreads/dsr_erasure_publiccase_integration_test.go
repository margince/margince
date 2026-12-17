// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package privacyreads

// Fulfilling an erasure case that a data subject opened THEMSELVES, through the
// public confirm link, against the real privacy.Eraser.
//
// The suite beside this drives cases made by an officer through CreateDSR, and
// those carry no source_submission_id. A case opened from a confirm link does,
// and that reference is what makes this path different: the erasure deletes the
// submission the case points at, so the delete has to reach the case row too.
//
// FulfilErasure holds that row under FOR UPDATE for the whole erase — the
// guarantee TestFulfillErasureHoldsTheRequestLockedAcrossTheErase exists to
// pin — and the erase runs in its own transaction. A foreign key that made the
// delete update the locked row would have the fulfilment wait on a lock it is
// holding itself, which is a wait nothing can end.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedSubmissionBackedErasureCase opens an erasure case the way the public
// confirm edge does: a submission row first, then a case naming it.
//
// Written here rather than driven through SubmitConfirmation because that path
// needs a live confirm token, and what this test turns on is the reference
// between the two rows, not how they came to exist.
func seedSubmissionBackedErasureCase(t *testing.T, e *integration.Env, contactID ids.UUID) ids.UUID {
	t.Helper()
	ctx := context.Background()
	var tokenID, submissionID, caseID ids.UUID
	pool := e.Pool
	if err := pool.QueryRow(ctx, `
		INSERT INTO confirm_token (contact_id, token_hash, delivered_to, expires_at)
		VALUES ($1, $2, $3, now() + interval '30 days')
		RETURNING id`, contactID, storekit.TokenHash(contactID.String()),
		"subject-"+contactID.String()+"@erasure.test").Scan(&tokenID); err != nil {
		t.Fatalf("seeding the confirm token: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO contact_confirm_submission (contact_id, token_id, kind)
		VALUES ($1, $2, 'erasure_request')
		RETURNING id`, contactID, tokenID).Scan(&submissionID); err != nil {
		t.Fatalf("seeding the subject's removal request: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO data_subject_request
		  (kind, subject_ref, contact_id, received_at, channel, due_at,
		   source_submission_id, receipt_reference)
		VALUES ('erasure', $1, $2, now(), 'confirm_link', now() + interval '1 month',
		        $3, $4)
		RETURNING id`, contactID.String(), contactID, submissionID,
		"DSR-"+contactID.String()[:10]).Scan(&caseID); err != nil {
		t.Fatalf("seeding the rights case: %v", err)
	}
	return caseID
}

// TestFulfillingAnErasureCaseTheSubjectOpenedCompletes is the whole point: a
// subject who asks to be removed through their own link must actually be
// removable.
//
// The deadline is what makes the assertion honest. A self-deadlock does not
// fail, it WAITS — the fulfilment blocks on a row it holds itself — so without
// a bound this test would hang the suite instead of reporting anything.
func TestFulfillingAnErasureCaseTheSubjectOpenedCompletes(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contactID := e.SeedContact(t, "Self-Requesting Subject", nil)
	caseID := seedSubmissionBackedErasureCase(t, e, contactID)

	h := consent.NewHandlers(e.DB()).WithEraser(privacy.NewEraser(e.DB()).WithEdgeInvalidator(search.RecomputeEdgesForActivities))

	done := make(chan int, 1)
	go func() {
		w := fulfilErasureDSR(t, e, h, caseID, `{"status":"fulfilled"}`)
		done <- w.Code
	}()

	select {
	case code := <-done:
		if code != http.StatusOK {
			t.Fatalf("fulfilling the subject's own erasure request answered %d, want 200", code)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("fulfilling an erasure case the subject opened never finished — the erase deletes " +
			"the submission the case points at, and the case row FulfilErasure holds locked is the " +
			"one that delete has to touch, so the fulfilment waits on itself and no subject who " +
			"asked through their own link can ever be erased")
	}

	// AND THE CASE STOPS NAMING THEM. The erasure's own retirement skips this
	// row — it cannot touch one the fulfilment holds locked — so the fulfilment
	// tombstones it in the statement that closes it. Without that, the one case
	// an erased subject is certain to have, the erasure request itself, would
	// survive the erasure still carrying the identity they gave to make it.
	var subjectRef, status string
	var resolution, stillLinked *string
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT subject_ref, status, resolution, contact_id::text
			  FROM data_subject_request WHERE id = $1`, caseID).
			Scan(&subjectRef, &status, &resolution, &stillLinked)
	}); err != nil {
		t.Fatalf("reading the fulfilled case: %v", err)
	}
	if status != "fulfilled" {
		t.Errorf("the case is %q, want fulfilled — the controller must be able to show it "+
			"performed the erasure", status)
	}
	// subject_ref DELIBERATELY survives on this one row: a replayed fulfilment
	// resolves the contact through it, and the replay must stay idempotent.
	// finalizeErasureFulfil says so at the statement. What must not survive is
	// the officer's prose and the contact link, both checked below.
	if subjectRef == "" {
		t.Error("the fulfilled case lost the reference a replayed fulfilment resolves through")
	}
	if stillLinked != nil {
		t.Error("the fulfilled case still names the erased contact")
	}
	if resolution != nil && *resolution != "erased" {
		t.Errorf("the fulfilled case carries the officer's prose %q, which can name or quote "+
			"the subject", *resolution)
	}
}
