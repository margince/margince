// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package generatedsummary_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A task explanation and a status line are purged by what they may quote, not
// by a record. A save of either is still stored only while its input stands,
// and it waits out a purge of a contact in flight.
func TestProseThatMayQuoteAContactIsSavedOnTheTermsOfASummary(t *testing.T) {
	t.Parallel()
	e := setup(t)
	impatient := e.impatient(t)
	reader, task := e.reader(t), ids.From[ids.ActivityKind](e.note(t))
	record := generatedsummary.StandingRecord{EntityType: "company", EntityID: e.company(t).UUID}
	cited := e.note(t)
	saves := []struct {
		name   string
		save   func(pool *pgxpool.Pool, fingerprint string, standing generatedsummary.Standing) error
		stored func() string
	}{
		{"a task explanation", func(pool *pgxpool.Pool, fingerprint string, standing generatedsummary.Standing) error {
			return generatedsummary.SaveTaskExplanation(e.ctx, pool, reader, task, written(fingerprint), standing)
		}, func() string {
			entry, _, err := generatedsummary.ReadTaskExplanation(e.ctx, e.pool, reader, task)
			if err != nil {
				t.Fatalf("reading the task explanation: %v", err)
			}
			return entry.Fingerprint
		}},
		{"a status line", func(pool *pgxpool.Pool, fingerprint string, standing generatedsummary.Standing) error {
			return generatedsummary.SaveStandingLine(e.ctx, pool, record, generatedsummary.StandingLine{
				Text: fingerprint, Evidence: []ids.UUID{cited}, Language: "en", Fingerprint: fingerprint, WrittenAt: writtenAt,
			}, standing)
		}, func() string {
			line := e.line(t, record)
			if line == nil {
				return ""
			}
			return line.Fingerprint
		}},
	}

	for _, c := range saves {
		if err := c.save(e.pool, "the first reading", reads("the first reading")); err != nil {
			t.Fatalf("saving %s: %v", c.name, err)
		}
		if err := c.save(e.pool, "read before the change", reads("as it stands now")); err != nil {
			t.Fatalf("%s whose input moved errored rather than storing nothing: %v", c.name, err)
		}
		if got := c.stored(); got != "the first reading" {
			t.Errorf("%s reads back as %q, want the first reading left in place", c.name, got)
		}
	}

	purging := e.begin(t)
	if err := generatedsummary.ForgetContacts(e.ctx, purging, e.contact(t)); err != nil {
		t.Fatalf("forgetting a contact in the open transaction: %v", err)
	}
	for _, c := range saves {
		if err := c.save(impatient, "racing", reads("racing")); !waitedOnALock(err) {
			t.Errorf("%s saved beside an uncommitted purge returned %v, want it to wait for the purge", c.name, err)
		}
	}
	if err := purging.Commit(e.ctx); err != nil {
		t.Fatalf("committing the purge: %v", err)
	}
}
