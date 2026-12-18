// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// openDeal writes an open deal the rep owns.
func (e *loadEnv) openDeal(t *testing.T) ids.UUID {
	t.Helper()
	pipeline, stage, deal := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`, stage, pipeline)
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Deal A', 'open', $2, $3, $4, 'manual', 'system')`, deal, e.rep, pipeline, stage)
	return deal
}

type followUpMailEnv struct {
	*mailThreads
	deal   ids.UUID
	thread string
}

func newFollowUpMailEnv(t *testing.T) *followUpMailEnv {
	t.Helper()
	e := setupLoad(t)
	m := &mailThreads{e: e, store: NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))), contact: e.buyer(t)}
	return &followUpMailEnv{mailThreads: m, deal: e.openDeal(t), thread: "follow-up-" + ids.NewV7().String()}
}

// onDeal files a mail the way the deal's timeline lists it.
func (f *followUpMailEnv) onDeal(t *testing.T, mail, deal ids.UUID) ids.UUID {
	t.Helper()
	f.e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, deal_id) VALUES ($1, $2, 'deal', $3)`, ids.NewV7(), mail, deal)
	return mail
}

// sent is an outbound mail on the deal, on the env's thread or a thread of its own.
func (f *followUpMailEnv) sent(t *testing.T, thread string, after time.Duration) ids.UUID {
	t.Helper()
	return f.onDeal(t, f.mail(t, "outbound", thread, after), f.deal)
}

func (f *followUpMailEnv) newThread() string { return "follow-up-" + ids.NewV7().String() }

// task files the follow-up task through the real writer, as the overnight review does.
func (f *followUpMailEnv) task(t *testing.T, mail ids.UUID, named bool) ids.UUID {
	t.Helper()
	return f.taskOn(t, mail, f.deal, named)
}

func (f *followUpMailEnv) taskOn(t *testing.T, mail, deal ids.UUID, named bool) ids.UUID {
	t.Helper()
	subject, system, sourceID := "Follow up on Acme", provenance.OvernightReconcileSource, provenance.FollowUpSourceID(deal, mail)
	in := LogActivityInput{
		Kind: string(crmcontracts.ActivityKindTask), Subject: &subject, Source: system,
		SourceSystem: &system, SourceID: &sourceID,
		Links: []ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}
	if named {
		in.SourceActivityID = &mail
	}
	out, _, err := f.store.LogActivity(f.e.asSeat(f.e.rep), in)
	if err != nil {
		t.Fatalf("filing the follow-up task: %v", err)
	}
	return ids.UUID(out.Id)
}

// drafts is the mail the task read back from the server offers to reply on.
func (f *followUpMailEnv) drafts(t *testing.T, task ids.UUID) *ids.UUID {
	t.Helper()
	got, err := f.store.GetActivity(f.e.asSeat(f.e.rep), ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the follow-up task: %v", err)
	}
	if got.FollowUpMailId == nil {
		return nil
	}
	id := ids.UUID(*got.FollowUpMailId)
	return &id
}

func TestAFollowUpTaskDraftsOnTheMailNobodyAnswered(t *testing.T) {
	t.Parallel()
	f := newFollowUpMailEnv(t)
	first := f.sent(t, f.thread, 0)

	for name, named := range map[string]bool{"named by source_activity_id": true, "named by the older source_id": false} {
		if got := f.drafts(t, f.task(t, first, named)); got == nil || *got != first {
			t.Errorf("%s: follow_up_mail_id = %v, want %v", name, got, first)
		}
	}

	newer := f.sent(t, f.thread, time.Hour)
	if got := f.drafts(t, f.task(t, first, true)); got == nil || *got != newer {
		t.Errorf("a newer mail of the thread: follow_up_mail_id = %v, want %v", got, newer)
	}
}

func TestAFollowUpTaskOffersNoReplyWhenThereIsNothingToAnswer(t *testing.T) {
	t.Parallel()
	f := newFollowUpMailEnv(t)

	call := ids.NewV7()
	f.e.exec(t, `INSERT INTO activity (id, kind, direction, subject, occurred_at, source, captured_by)
		VALUES ($1, 'call', 'outbound', 'a call', $2, 'seed', 'system')`, call, requestInstant)
	f.onDeal(t, call, f.deal)
	answeredThread := f.newThread()
	answered := f.sent(t, answeredThread, 0)
	otherDeal := f.sent(t, f.newThread(), 0)
	archived := f.sent(t, f.newThread(), 0)
	restricted := f.sent(t, f.newThread(), 0)
	tasks := map[string]ids.UUID{
		"a call":                   f.task(t, call, true),
		"a mail with a reply":      f.task(t, answered, true),
		"a mail refiled elsewhere": f.task(t, otherDeal, true),
		"an archived mail":         f.task(t, archived, true),
		"a restricted mail":        f.task(t, restricted, true),
	}

	f.onDeal(t, f.mail(t, "inbound", answeredThread, 2*time.Hour), f.deal)
	f.e.exec(t, `UPDATE activity_link SET deal_id = $2 WHERE activity_id = $1 AND deal_id = $3`, otherDeal, f.e.openDeal(t), f.deal)
	f.e.exec(t, `UPDATE activity SET archived_at = now() WHERE id = $1`, archived)
	f.e.exec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Controller', 'Statutory hold')`, restricted)
	f.e.exec(t, `UPDATE activity SET retention_class = 'commercial_correspondence', retention_class_at = now(), archived_at = now(),
		restricted_at = now(), restricted_reason = 'statutory retention', restricted_until = now() + interval '6 years'
		WHERE id = $1`, restricted)

	for name, task := range tasks {
		if got := f.drafts(t, task); got != nil {
			t.Errorf("%s: follow_up_mail_id = %v, want none", name, *got)
		}
	}
}

// A mail filed on two deals has one thread per deal. A later mail filed only on
// the second deal is no mail the first deal's task can draft on.
func TestAFollowUpTaskDraftsOnlyOnMailsFiledOnItsOwnDeal(t *testing.T) {
	t.Parallel()
	f := newFollowUpMailEnv(t)
	other := f.e.openDeal(t)
	shared := f.onDeal(t, f.sent(t, f.thread, 0), other)
	onlyOther := f.onDeal(t, f.mail(t, "outbound", f.thread, time.Hour), other)
	mine, theirs := f.taskOn(t, shared, f.deal, true), f.taskOn(t, shared, other, true)

	kind := string(crmcontracts.ActivityKindTask)
	rows, _, err := f.store.ListActivities(f.e.asSeat(f.e.rep), ListActivitiesInput{Kind: &kind})
	if err != nil {
		t.Fatalf("listing the follow-up tasks: %v", err)
	}
	drafts := map[ids.UUID]*ids.UUID{}
	for _, row := range rows {
		if row.FollowUpMailId != nil {
			drafts[ids.UUID(row.Id)] = new(ids.UUID(*row.FollowUpMailId))
		}
	}
	if got := drafts[theirs]; got == nil || *got != onlyOther {
		t.Errorf("the second deal's task: follow_up_mail_id = %v, want %v", got, onlyOther)
	}
	if got := drafts[mine]; got != nil && *got == onlyOther {
		t.Errorf("the first deal's task drafts on %v, a mail filed only on the other deal", onlyOther)
	}
}
