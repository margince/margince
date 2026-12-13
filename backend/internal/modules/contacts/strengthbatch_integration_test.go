// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The batch read answers every contact the way ContactStrength answers it
// alone: the same score and the same contributing activities, newest first.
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

	got, err := e.store.StrengthsWithEvidence(e.as(), []ids.ContactID{busy, quiet, idle}, now)
	if err != nil {
		t.Fatalf("StrengthsWithEvidence: %v", err)
	}
	for _, id := range []ids.ContactID{busy, quiet, idle} {
		want, err := e.store.ContactStrength(e.as(), id, now)
		if err != nil {
			t.Fatalf("ContactStrength: %v", err)
		}
		one := got[id]
		if one.Strength != want.Strength || one.Bucket != want.Bucket {
			t.Errorf("contact %s: batch %d/%s, single %d/%s", id, one.Strength, one.Bucket, want.Strength, want.Bucket)
		}
		if !slices.Equal(one.ContributingIDs, want.ContributingIDs) {
			t.Errorf("contact %s: batch evidence %v, single %v", id, one.ContributingIDs, want.ContributingIDs)
		}
	}
	if len(got[busy].ContributingIDs) != 6 {
		t.Errorf("busy contact cites %d activities, want 6", len(got[busy].ContributingIDs))
	}
}

func TestStrengthsWithEvidenceOmitsAnUnknownContact(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	stranger := ids.New[ids.ContactKind]()
	got, err := e.store.StrengthsWithEvidence(e.as(), []ids.ContactID{stranger}, clocktest.Now(t).UTC())
	if err != nil {
		t.Fatalf("StrengthsWithEvidence: %v", err)
	}
	if _, present := got[stranger]; present {
		t.Error("an unreadable contact has an answer")
	}
}
