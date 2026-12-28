// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestMailAssessmentOwnerIsolation(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	owner := e.chatSeat(e.rep, true, principal.SeatFull)
	other := e.chatSeat(e.other, true, principal.SeatFull)
	id := e.waitingFrom(t, "Review the offer", "buyer@customer.test", e.buyer(t))
	add := func(user ids.UUID, posture string) {
		e.exec(t, `INSERT INTO capture_import(activity_id,user_id,posture_at_import) VALUES (@id,@user,@posture)`, pgx.NamedArgs{"id": id, "user": user, "posture": posture})
	}
	add(e.rep, "classified")
	if _, err := store.MailSnapshot(other, id); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("non-owner: %v", err)
	}
	add(e.other, "held")
	read := func() MailSnapshot {
		t.Helper()
		s, err := store.MailSnapshot(owner, id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	start := read()
	key := MailDecisionKey{Digest: start.Evidence.Digest}
	fingerprint := strings.Repeat("c", 64)
	predicted := MailAssessment{Work: "work", Origin: "machine", Reason: "decision", Confidence: 95, Configuration: fingerprint, Layers: []string{"core", "workspace"}}
	for range 2 {
		if err := store.SaveMailPrediction(owner, id, key, predicted); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(); got.Version != 1 || !got.Decision.Fresh || got.Decision.Work != "work" ||
		got.Decision.Configuration != fingerprint || !slices.Equal(got.Decision.Layers, predicted.Layers) {
		t.Fatalf("redelivery: %+v", got.Decision)
	}
	var events int
	if err := e.owner.QueryRow(t.Context(), `SELECT count(*) FROM event_outbox o JOIN audit_log a ON a.id::text=o.envelope #>> '{trace,audit_log_id}'
 WHERE o.envelope->>'type'='activity.mail_attention_changed' AND a.entity_id::text=@id
 AND a.entity_type='activity_mail_assessment' AND coalesce(o.envelope->'entity'->>'id','') IN ('','00000000-0000-0000-0000-000000000000')`, pgx.StrictNamedArgs{"id": start.ImportID.String()}).Scan(&events); err != nil || events != 1 {
		t.Fatalf("private correction events %d (%v)", events, err)
	}
	second, err := store.MailSnapshot(other, id)
	if err != nil || second.Version != 0 || second.Evidence.Digest == key.Digest {
		t.Fatalf("seat isolation: %v", err)
	}
	if err := store.SaveMailPrediction(other, id, key, predicted); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("cross-seat: %v", err)
	}
	key.Version = 1
	if err := store.CorrectMailWork(owner, id, key, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveMailPrediction(owner, id, key, predicted); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("late answer: %v", err)
	}
	if err := store.CorrectMailWork(owner, id, key, new("spam")); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	if _, err := read().admit(MailDecisionKey{Digest: key.Digest, Version: 2}, MailAssessment{Origin: "delegate"}); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatal("agent could override owner clear")
	}
	if err := store.CorrectReplyVerdict(owner, id, nil); err != nil {
		t.Fatal(err)
	}
	e.exec(t, `UPDATE activity SET body='New offer',version=version+1 WHERE id=@id`, pgx.NamedArgs{"id": id})
	changed := read()
	if changed.Decision.Origin != "human" || changed.Decision.Reason != "cleared" || changed.Decision.Fresh || !changed.HumanReply || changed.Version != 2 {
		t.Fatalf("cleared judgment lost: %+v human reply %t", changed.Decision, changed.HumanReply)
	}
	if err := store.SaveMailPrediction(owner, id, MailDecisionKey{Digest: changed.Evidence.Digest, Version: 2}, predicted); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("overrode human clear: %v", err)
	}
}

func TestMailAssessmentReviewAndRollback(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := hiddenStore(e)
	id := e.seedPersonalWait(t, "Can you check?", e.buyer(t))
	e.exec(t, `INSERT INTO capture_import(activity_id,user_id) VALUES (@id,@reader)`, pgx.NamedArgs{"id": id, "reader": e.rep})
	reg, err := config.NewRegistry([]config.Any{ShowMailAttention, ShowMailSuggestions})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{Environ: []string{ShowMailAttention.Env() + "=true"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := config.WithBound(e.as(), cfg)
	writer := config.WithBound(e.chatSeat(e.rep, true, principal.SeatFull), cfg)
	correct := func(category *string) {
		t.Helper()
		p, err := store.GetEmailPresentation(writer, ids.ActivityID{UUID: id}, nil)
		if err != nil || p.MailAttention == nil || !p.MailAttention.CanCorrect {
			t.Fatalf("owner presentation: %v %+v", err, p.MailAttention)
		}
		key := MailDecisionKey{Digest: p.MailAttention.Digest, Version: p.MailAttention.Version}
		if err := store.CorrectMailWork(writer, id, key, category); err != nil {
			t.Fatal(err)
		}
	}
	hidden := func(want bool) {
		t.Helper()
		rows, err := store.HiddenWaitingRows(ctx, clocktest.Now(t), HiddenRuleSetAside)
		if err != nil || holds(rows, id) != want {
			t.Fatalf("hidden=%t want %t, err %v", holds(rows, id), want, err)
		}
	}
	hidden(false)
	const share = "Nguyễn O’Neil O'Brien shared a document with you.\r\n\r\nhttps://docs.google.com/document/d/demo"
	setBody := func(text string) {
		t.Helper()
		e.exec(t, `UPDATE activity SET body=@body,sender_is_machine=true,body_completeness='complete' WHERE id=@id`, pgx.NamedArgs{"id": id, "body": text})
	}
	setBody(share)
	notice, err := store.MailSnapshot(writer, id)
	if err != nil {
		t.Fatal(err)
	}
	choice := notice.LocalAssessment(clocktest.Now(t))
	if choice.Work != "automation" {
		t.Fatalf("notice: %+v", choice)
	}
	if err := store.SaveMailPrediction(writer, id, MailDecisionKey{Digest: notice.Evidence.Digest, Version: notice.Version}, choice); err != nil {
		t.Fatal(err)
	}
	hidden(true)
	setBody(share + "\r\nCan you check the amounts?")
	hidden(false)
	correct(new("automation"))
	hidden(true)
	if holds(hiddenRows(t, e, HiddenRuleSetAside), id) {
		t.Fatal("disabled reader consumed private choice")
	}
	correct(nil)
	hidden(false)
	snapshot, err := store.MailSnapshot(writer, id)
	if err != nil {
		t.Fatal(err)
	}
	key := MailDecisionKey{Digest: snapshot.Evidence.Digest, Version: snapshot.Version}
	admin, ok := principal.Actor(writer)
	if !ok {
		t.Fatal("missing mailbox owner")
	}
	admin.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true, Update: true, Delete: true}
	if _, err := store.ArchiveActivity(principal.WithActor(writer, admin), ids.ActivityID{UUID: id}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.CorrectMailWork(writer, id, key, new("work")); !errors.Is(err, apperrors.ErrArchived) {
		t.Fatalf("archived correction: %v", err)
	}
}

func TestMailAssessmentOlderWorkSurvivesAcknowledgment(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	owner := e.chatSeat(e.rep, true, principal.SeatFull)
	request := seedEmailRequest(t, e, "Send proposal", "commitment", OwedVerdictAsksUs)
	if err := store.CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ack := seedEmailRequest(t, e, "Noted", "other", OwedVerdictInformsUs)
	current := seedEmailRequest(t, e, "Can we meet?", "other", OwedVerdictInformsUs)
	connectAssessmentThread(t, e, request, ack, current)
	read := func() MailEvidence {
		t.Helper()
		s, err := store.MailSnapshot(owner, current)
		if err != nil {
			t.Fatal(err)
		}
		return s.Evidence
	}
	got := read()
	if len(got.Prior) != 2 || got.Prior[0].Text != "Noted" || got.Prior[1].Text != "Send proposal" || len(got.Tasks) != 1 || got.Tasks[0].Done {
		t.Fatalf("missing prior state %+v", got)
	}
	args := pgx.NamedArgs{"id": request}
	e.exec(t, `UPDATE activity_participant SET address='other@example.test' WHERE activity_id=@id AND role='to'`, args)
	if stale := read(); len(stale.Tasks) != 0 || stale.Digest == got.Digest {
		t.Fatal("an automatic request for another recipient supplied work")
	}
	e.exec(t, `UPDATE activity_participant SET address=@address WHERE activity_id=@id AND role='to'`, pgx.NamedArgs{"id": request, "address": "rep-" + e.rep.String() + "@load.test"})
	if len(read().Tasks) != 1 {
		t.Fatal("the reader's address did not restore the open request")
	}
	e.exec(t, `UPDATE activity SET subject='Fwd: Proposal' WHERE id=@id`, args)
	if fwd := read(); !fwd.ContextCut || len(fwd.Prior) != 1 || fwd.Prior[0].Text != "Noted" || fwd.Digest == got.Digest {
		t.Fatal("a forward supplied context or failed to invalidate the decision")
	}
	e.exec(t, `UPDATE activity SET subject='Send proposal' WHERE id=@id`, args)
	e.exec(t, `UPDATE activity SET is_done=true,done_at=now() WHERE source_activity_id=@id AND kind='task'`, args)
	if done := read(); len(done.Tasks) != 1 || !done.Tasks[0].Done || done.Digest == got.Digest {
		t.Fatal("completion did not change the evidence")
	}
	e.exec(t, `UPDATE activity SET done_at=now()+interval '4 days' WHERE source_activity_id=@id AND kind='task'`, args)
	if len(read().Tasks) != 0 {
		t.Fatal("a later completion leaked into the assessment")
	}
	e.exec(t, `UPDATE activity SET done_at=now() WHERE source_activity_id=@id AND kind='task'`, args)
	if len(read().Tasks) != 1 {
		t.Fatal("missing task before holding its source")
	}
	e.exec(t, `UPDATE activity SET archived_at=now() WHERE id=@id`, args)
	if len(read().Tasks) != 0 {
		t.Fatal("archived mail supplied a task")
	}
	e.exec(t, `UPDATE activity SET archived_at=NULL WHERE id=@id`, args)
	if len(read().Tasks) != 1 {
		t.Fatal("missing task after restoring the source")
	}
	e.exec(t, `UPDATE capture_import SET verdict_status='held_by_owner' WHERE activity_id=@id`, pgx.NamedArgs{"id": request})
	if held := read(); len(held.Tasks) != 0 || len(held.Prior) != 1 || held.Prior[0].Text != "Noted" || held.Digest == got.Digest {
		t.Fatal("held source leaked through the task")
	}
	e.exec(t, `UPDATE capture_import SET delivered_by=ARRAY['other'] WHERE activity_id=@id`, pgx.NamedArgs{"id": ack})
	if len(read().Prior) != 0 {
		t.Fatal("another mailbox supplied context")
	}
}

func connectAssessmentThread(t *testing.T, e *loadEnv, messages ...ids.UUID) {
	t.Helper()
	for i, id := range messages {
		e.exec(t, `UPDATE activity SET captured_by='connector:gmail',inbound_sender_authenticated=true,
    occurred_precision='instant',thread_key=@thread,body_completeness='complete',
    occurred_at=now()+@offset*interval '1 day',body=subject WHERE id=@id`, pgx.NamedArgs{"id": id, "thread": messages[0].String(), "offset": i + 1})
		e.exec(t, `UPDATE capture_import SET verdict_status='cleared',delivered_by=ARRAY['fixture'] WHERE activity_id=@id`, pgx.NamedArgs{"id": id})
	}
}

func TestMailAssessmentRetainsOpenTasksWhenHistoryOverflows(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	owner := e.chatSeat(e.rep, true, principal.SeatFull)
	var requests []ids.UUID
	for range maxEarlierTasks + 1 {
		requests = append(requests, seedEmailRequest(t, e, "Send proposal", "commitment", OwedVerdictAsksUs))
	}
	if err := store.CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	current := seedEmailRequest(t, e, "Approved", "other", OwedVerdictInformsUs)
	connectAssessmentThread(t, e, append(requests, current)...)
	e.exec(t, `UPDATE activity SET is_done=true,done_at=now(),updated_at=now()+interval '1 day' WHERE source_activity_id=@id AND kind='task'`, pgx.NamedArgs{"id": requests[0]})
	read := func(cut bool) {
		t.Helper()
		snap, err := store.MailSnapshot(owner, current)
		if err != nil {
			t.Fatal(err)
		}
		got := snap.Evidence
		if got.ContextCut != cut || len(got.Tasks) != maxEarlierTasks {
			t.Fatalf("cut %t tasks %d, want cut %t and %d tasks", got.ContextCut, len(got.Tasks), cut, maxEarlierTasks)
		}
		for _, task := range got.Tasks {
			if task.Done {
				t.Fatal("newer closed task displaced an open one")
			}
		}
	}
	read(true)
	e.exec(t, `UPDATE capture_import SET verdict_status='held_by_owner' WHERE activity_id=@id`, pgx.NamedArgs{"id": requests[0]})
	read(false)
}

func TestMailSnapshotUnreadImages(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	owner := e.chatSeat(e.rep, true, principal.SeatFull)
	id := e.waitingFrom(t, "Call the supplier", "buyer@customer.test", e.buyer(t))
	e.exec(t, `INSERT INTO capture_import(activity_id,user_id,posture_at_import) VALUES (@id,@user,'classified')`, pgx.NamedArgs{"id": id, "user": e.rep})
	check := func(want bool) {
		t.Helper()
		s, err := store.MailSnapshot(owner, id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Evidence.imagesOnly != want || want && !s.Evidence.PartialMail() {
			t.Fatalf("images only %t, state %s, want images only %t", s.Evidence.imagesOnly, s.Evidence.DocumentState, want)
		}
	}
	add := func(name, mime string) {
		t.Helper()
		e.exec(t, `INSERT INTO attachment(entity_type,entity_id,owner_activity_id,filename,content_type,storage_key,source,captured_by)
 VALUES ('activity',@id,@id,@name,@mime,@key,'manual','human:test')`, pgx.NamedArgs{"id": id, "name": name, "mime": mime, "key": ids.NewV7().String()})
	}
	check(false)
	add("logo.png", "image/png")
	check(true)
	add("draft.pdf", "application/pdf")
	check(false)
}
