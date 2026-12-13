// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// seedPrivateContact writes a contact only its owner may read.
func (e *dedupeEnv) seedPrivateContact(t *testing.T, name string, owner ids.UUID) ids.ContactID {
	t.Helper()
	id := ids.New[ids.ContactKind]()
	ctx := e.as()
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO contact (id, full_name, owner_id, source, captured_by, visibility)
			VALUES ($1, $2, $3, 'manual', 'human:test', 'owner')`, id, name, owner)
		return err
	}); err != nil {
		t.Fatalf("seeding contact %s: %v", name, err)
	}
	return id
}

func (e *dedupeEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	ctx := e.as()
	if err := e.store.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// seedManyAt files n workspace emails at one instant on a contact.
func (e *dedupeEnv) seedManyAt(t *testing.T, contactID ids.ContactID, n int, at time.Time) {
	t.Helper()
	e.exec(t, `
		WITH made AS (
			INSERT INTO activity (id, kind, subject, direction, occurred_at, source_system, source_id, source, captured_by)
			SELECT gen_random_uuid(), 'email', 'Tied', 'outbound', $1, 'gmail', gen_random_uuid()::text, 'gmail:seed', 'connector:gmail'
			FROM generate_series(1, $3::int)
			RETURNING id)
		INSERT INTO activity_link (activity_id, entity_type, contact_id) SELECT id, 'contact', $2 FROM made`,
		at, contactID, n)
}

// assertBatchMatchesSingle holds the batch read to the single read for every
// id. Strength, bucket and evidence agree. A contact is absent from the batch
// when the single read answers not found.
func (e *dedupeEnv) assertBatchMatchesSingle(ctx context.Context, t *testing.T, asked []ids.ContactID, now time.Time) map[ids.ContactID]RelationshipStrength {
	t.Helper()
	got, err := e.store.StrengthsWithEvidence(ctx, asked, now)
	if err != nil {
		t.Fatalf("StrengthsWithEvidence: %v", err)
	}
	for _, id := range asked {
		want, err := e.store.ContactStrength(ctx, id, now)
		one, present := got[id]
		if errors.Is(err, apperrors.ErrNotFound) {
			if present {
				t.Errorf("contact %s: the batch answers a contact the single read hides", id)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ContactStrength: %v", err)
		}
		if !present {
			t.Errorf("contact %s: the batch drops a contact the single read answers", id)
			continue
		}
		if one.Strength != want.Strength || one.Bucket != want.Bucket {
			t.Errorf("contact %s: batch %d/%s, single %d/%s", id, one.Strength, one.Bucket, want.Strength, want.Bucket)
		}
		if !slices.Equal(one.ContributingIDs, want.ContributingIDs) {
			t.Errorf("contact %s: batch evidence %v, single %v", id, one.ContributingIDs, want.ContributingIDs)
		}
	}
	return got
}

func TestStrengthsWithEvidenceMatchTheSingleRead(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	busy := e.seedVisibleContact(t, "Busy Contact")
	quiet := e.seedVisibleContact(t, "Quiet Contact")
	idle := e.seedVisibleContact(t, "Idle Contact")
	for i := range 6 {
		direction := "inbound"
		if i%2 == 0 {
			direction = "outbound"
		}
		e.seedInteraction(t, busy, now.Add(-time.Duration(i+1)*24*time.Hour), direction)
	}
	e.seedInteraction(t, quiet, now.Add(-72*time.Hour), "outbound")
	got := e.assertBatchMatchesSingle(e.as(), t, []ids.ContactID{busy, quiet, idle}, now)
	if len(got[busy].ContributingIDs) != 6 {
		t.Errorf("busy contact cites %d activities, want 6", len(got[busy].ContributingIDs))
	}
}

func TestStrengthsWithEvidenceAnswerNoContactTheReaderMayNotSee(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	mine := e.seedPrivateContact(t, "Mine", e.rep)
	hidden := e.seedPrivateContact(t, "Hidden", e.otherRep)
	stranger := ids.New[ids.ContactKind]()
	e.seedInteraction(t, mine, now.Add(-24*time.Hour), "outbound")
	e.seedInteraction(t, hidden, now.Add(-24*time.Hour), "outbound")
	got := e.assertBatchMatchesSingle(e.asOwnRows(), t, []ids.ContactID{mine, hidden, stranger}, now)
	if _, ok := got[hidden]; ok {
		t.Error("a contact outside the reader's row scope has an answer")
	}
	if _, ok := got[mine]; !ok {
		t.Error("the reader's own contact has no answer")
	}
}

func TestBothReadsAnswerAnArchivedContact(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	live := e.seedVisibleContact(t, "Live")
	gone := e.seedVisibleContact(t, "Archived")
	e.seedInteraction(t, live, now.Add(-24*time.Hour), "outbound")
	e.seedInteraction(t, gone, now.Add(-24*time.Hour), "outbound")
	e.exec(t, `UPDATE contact SET archived_at = now() WHERE id = $1`, gone)
	if _, err := e.store.ContactStrength(e.as(), gone, now); err != nil {
		t.Fatalf("the single read of an archived contact answered %v, want its strength", err)
	}
	got := e.assertBatchMatchesSingle(e.as(), t, []ids.ContactID{live, gone}, now)
	if got[gone].Strength == 0 || len(got[gone].ContributingIDs) != 1 {
		t.Errorf("the batch answers the archived contact %+v, want its strength and evidence", got[gone])
	}
}

func TestBothReadsLeaveOutRestrictedAndArchivedActivity(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	contact := e.seedVisibleContact(t, "Mixed")
	open := e.seedInteractionOfKind(t, contact, "email", now.Add(-24*time.Hour), "outbound")
	private := e.seedInteractionOfKind(t, contact, "email", now.Add(-48*time.Hour), "outbound")
	archived := e.seedInteractionOfKind(t, contact, "email", now.Add(-72*time.Hour), "outbound")
	e.exec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, private)
	e.exec(t, `UPDATE activity SET archived_at = now() WHERE id = $1`, archived)
	got := e.assertBatchMatchesSingle(e.as(), t, []ids.ContactID{contact}, now)
	if cited := got[contact].ContributingIDs; !slices.Equal(cited, []ids.ActivityID{open}) {
		t.Errorf("evidence = %v, want only the open activity %v", cited, open)
	}
}

func TestDuplicateIdsAnswerOnce(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	contact := e.seedVisibleContact(t, "Twice")
	e.seedInteraction(t, contact, now.Add(-24*time.Hour), "outbound")
	got := e.assertBatchMatchesSingle(e.as(), t, []ids.ContactID{contact, contact}, now)
	if len(got) != 1 || len(got[contact].ContributingIDs) != 1 {
		t.Errorf("duplicate ids answered %d contacts with %d cited, want 1 and 1", len(got), len(got[contact].ContributingIDs))
	}
}

func TestEvidenceAtTheCapIsTheSameInBothReadsWhenTimestampsTie(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	now := clocktest.Now(t).UTC()
	contact := e.seedVisibleContact(t, "Tied")
	e.seedManyAt(t, contact, relStrengthEvidenceCap+5, now.Add(-24*time.Hour))
	got := e.assertBatchMatchesSingle(e.as(), t, []ids.ContactID{contact}, now)
	cited := got[contact].ContributingIDs
	if len(cited) != relStrengthEvidenceCap {
		t.Fatalf("cited %d activities, want the cap %d", len(cited), relStrengthEvidenceCap)
	}
	if !slices.IsSortedFunc(cited, func(a, b ids.ActivityID) int { return bytes.Compare(b.UUID[:], a.UUID[:]) }) {
		t.Error("tied activities are not cited by id, newest first")
	}
}

func TestStrengthsWithEvidenceAsksTheGateBeforeAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.rep.String(), UserID: e.rep,
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
	if _, err := e.store.StrengthsWithEvidence(ctx, nil, clocktest.Now(t)); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("an empty ask without the contact grant answered %v, want permission denied", err)
	}
}
