// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *qualifyingEnv) addAddress(t *testing.T, address string) {
	t.Helper()
	if _, err := e.owner.Exec(e.ctx, `INSERT INTO contact_email (contact_id, email, is_primary, source, captured_by)
		VALUES ($1, $2, false, 'manual', 'human:x')`, e.contact, address); err != nil {
		t.Fatal(err)
	}
}

func (e *qualifyingEnv) stopAddress(t *testing.T, address string) {
	t.Helper()
	if _, err := e.owner.Exec(e.ctx, `INSERT INTO communication_suppression (address, kind, source, captured_by, decided_by_level)
		VALUES ($1, 'subject_request', 'test', 'human:x', 'subject')`, address); err != nil {
		t.Fatal(err)
	}
}

func (e *qualifyingEnv) singleGuard(t *testing.T) (string, string) {
	t.Helper()
	now := clocktest.Now(t)
	v := e.verdictAt(t, now.Add(-defaultReplyWindow), now)
	return v.State, string(v.ReasonCode)
}

func (e *qualifyingEnv) batchGuard(t *testing.T) ChannelGuard {
	t.Helper()
	var got ChannelGuards
	var found bool
	if err := e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
		m, err := ContactChannelGuardsTx(e.ctx, tx, []ids.UUID{e.contact.UUID}, clocktest.Now(t))
		got, found = m[e.contact.UUID]
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("the contact is missing from the batch answer")
	}
	return got.Email
}

// The Home batch answers what the contact page answers, case by case. Every
// case plants its facts on one contact and asks both.
func TestTheChannelGuardsAgreeWithTheContactGuard(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		plan func(t *testing.T, e *qualifyingEnv)
		want string
	}{
		{"nothing on file", func(t *testing.T, e *qualifyingEnv) {}, VerdictUnknown},
		{"a stop held against the contact", func(t *testing.T, e *qualifyingEnv) {
			if _, err := e.owner.Exec(e.ctx, `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
				VALUES ($1, 'subject_request', 'test', 'human:x', 'subject')`, e.contact); err != nil {
				t.Fatal(err)
			}
		}, VerdictBlocked},
		{"a stop on the only address", func(t *testing.T, e *qualifyingEnv) {
			e.stopAddress(t, "dana.address@example.test")
		}, VerdictBlocked},
		{"a stop on one of two addresses", func(t *testing.T, e *qualifyingEnv) {
			e.addAddress(t, "dana.second@example.test")
			e.stopAddress(t, "dana.address@example.test")
		}, VerdictUnknown},
		{"a stop on both addresses", func(t *testing.T, e *qualifyingEnv) {
			e.addAddress(t, "dana.second@example.test")
			e.stopAddress(t, "dana.address@example.test")
			e.stopAddress(t, "dana.second@example.test")
		}, VerdictBlocked},
		{"a recent message from the contact", func(t *testing.T, e *qualifyingEnv) {
			e.inbound(t, clocktest.Now(t).Add(-24*time.Hour))
		}, VerdictAllowed},
		{"an old message from the contact", func(t *testing.T, e *qualifyingEnv) {
			e.inbound(t, clocktest.Now(t).Add(-400*24*time.Hour))
		}, VerdictUnknown},
		{"copied on mail filed under this contact", func(t *testing.T, e *qualifyingEnv) {
			e.filedInbound(t, "cc")
		}, VerdictUnknown},
		{"relinked attendee", func(t *testing.T, e *qualifyingEnv) {
			e.relinkedMeeting(t, -24*time.Hour)
		}, VerdictUnknown},
		{"a captured meeting", func(t *testing.T, e *qualifyingEnv) {
			e.attendedMeeting(t, -24*time.Hour, "connector:gcal", "", "")
		}, VerdictAllowed},
		{"a statement on record", func(t *testing.T, e *qualifyingEnv) {
			if _, err := e.store.RecordQualifyingEvent(e.ctx, e.contact, RecordQualifyingEventInput{
				Kind: KindRequestedBySubject, Note: "asked on the phone", OccurredAt: clocktest.Now(t).Add(-time.Hour),
			}); err != nil {
				t.Fatal(err)
			}
		}, VerdictAllowed},
		{"the member's own mark", func(t *testing.T, e *qualifyingEnv) { e.mark(t) }, VerdictAllowed},
		{"an explicit yes", func(t *testing.T, e *qualifyingEnv) { e.grant(t, "granted") }, VerdictAllowed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := setupQualifying(t)
			e.addAddress(t, "dana.address@example.test")
			c.plan(t, e)
			state, reason := e.singleGuard(t)
			batch := e.batchGuard(t)
			if state != c.want {
				t.Fatalf("the contact guard answers %q (%s), the case expects %q", state, reason, c.want)
			}
			if batch.Verdict != state || batch.ReasonCode != reason {
				t.Errorf("the batch guard answers %+v, the contact guard %q %q", batch, state, reason)
			}
		})
	}
}
