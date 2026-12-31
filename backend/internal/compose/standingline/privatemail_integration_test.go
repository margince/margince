// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package standingline_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/standingline"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// scriptedLine answers every check with one line citing the newest activity,
// which the request shows as a1, and keeps the last request.
type scriptedLine struct {
	text  string
	calls int
	saw   string
}

func (s *scriptedLine) Complete(_ context.Context, req model.Request) (model.Response, error) {
	s.calls++
	s.saw = req.Messages[0].Content
	return model.Response{Text: `{"keep_previous":false,"sentences":[{"text":"` + s.text +
		`","evidence":[{"entity_type":"activity","entity_id":"a1"}]}]}`}, nil
}

const (
	quotedAsk   = "our budget is 40000"
	mailThread  = "budget-thread"
	plannedCall = "We call on Monday."
)

// lineScene is a contact with a mail, a task that quotes it, and a newer note.
type lineScene struct {
	*integration.Env
	contact, mail, task, note ids.UUID
	lane                      *scriptedLine
	refresher                 *standingline.Refresher
}

func newLineScene(t *testing.T) *lineScene {
	t.Helper()
	e := integration.Setup(t)
	const address = "anna@kunde.example"
	now := clocktest.Now(t).UTC().Add(-time.Hour)
	s := &lineScene{Env: e, contact: integration.SeedLinkedContact(t, e, address), lane: &scriptedLine{text: "A call is planned for Monday."}}
	s.mail = s.log(t, activities.LogActivityInput{
		Kind: "email", Subject: new("Budget"), Body: new("Hello, " + quotedAsk), Direction: new("inbound"),
		OccurredAt: &now, CounterpartyEmail: address, ThreadKey: mailThread,
	})
	s.task = s.log(t, activities.LogActivityInput{
		Kind: "task", Subject: new("Reply"), Body: new("Anna wrote: " + quotedAsk), SourceActivityID: &s.mail, OccurredAt: &now,
	})
	s.note = s.log(t, activities.LogActivityInput{
		Kind: "note", Subject: new("Next call"), Body: new(plannedCall), OccurredAt: new(now.Add(time.Minute)),
	})
	s.refresher = standingline.NewRefresher(e.Pool, e.Activities, s.lane,
		func() string { return "test" }, func() time.Time { return now })
	return s
}

func (s *lineScene) log(t *testing.T, in activities.LogActivityInput) ids.UUID {
	t.Helper()
	in.Source, in.Links = "manual", []activities.ActivityLinkInput{{EntityType: "contact", EntityID: s.contact}}
	row, _, err := s.Activities.LogActivity(s.Admin(), in)
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(row.Id)
}

func (s *lineScene) check(activity ids.UUID) error {
	return s.refresher.Refresh(principal.SystemActing(s.Admin(), "system:standing-line"), ids.From[ids.ActivityKind](activity))
}

func (s *lineScene) setAudience(t *testing.T, activity ids.UUID, audience string) {
	t.Helper()
	if _, err := s.Activities.SetAudience(s.Admin(), ids.From[ids.ActivityKind](activity), activities.SetAudienceInput{Audience: audience}); err != nil {
		t.Fatal(err)
	}
}

// awaitVerdict makes the mail routinely private on a thread its importing seat still waits on.
func (s *lineScene) awaitVerdict(t *testing.T) {
	t.Helper()
	s.WsExec(t, `UPDATE activity SET audience='participants', audience_reason='workspace_floor' WHERE id=$1`, s.mail)
	s.WsExec(t, `INSERT INTO capture_import (activity_id, user_id, posture_at_import) VALUES ($1, $2, 'classified')`, s.mail, s.AdminUser)
	s.WsExec(t, `INSERT INTO capture_thread_verdict (user_id, thread_key, status) VALUES ($1, $2, 'pending')`, s.AdminUser, mailThread)
}

// The status line reads no mail a model may not read, nor a task that quotes one.
func TestTheStatusLineLeavesOutMailAModelMayNotRead(t *testing.T) {
	t.Parallel()
	hide := func(t *testing.T, s *lineScene) {
		t.Helper()
		s.WsExec(t, `UPDATE activity SET hidden_at=now() WHERE id=$1`, s.mail)
	}
	for name, tc := range map[string]struct {
		limit      func(*testing.T, *lineScene)
		mail, task bool
	}{
		"open mail is read": {limit: func(*testing.T, *lineScene) {}, mail: true, task: true},
		"held by hand":      {limit: func(t *testing.T, s *lineScene) { t.Helper(); s.setAudience(t, s.mail, "participants") }},
		"hidden":            {limit: hide},
		"archived behind a request": {limit: func(t *testing.T, s *lineScene) {
			t.Helper()
			s.WsExec(t, `UPDATE activity SET source_system='email_request', source_id=$2 WHERE id=$1`, s.task, s.mail.String())
			s.WsExec(t, `UPDATE activity SET archived_at=now() WHERE id=$1`, s.mail)
		}},
		"awaiting its privacy check": {limit: func(t *testing.T, s *lineScene) {
			t.Helper()
			s.awaitVerdict(t)
		}},
		"private by a mailbox setting is read": {mail: true, task: true, limit: func(t *testing.T, s *lineScene) {
			t.Helper()
			s.WsExec(t, `UPDATE activity SET audience='participants', audience_reason='posture' WHERE id=$1`, s.mail)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newLineScene(t)
			tc.limit(t, s)
			if err := s.check(s.note); err != nil {
				t.Fatal(err)
			}
			if s.lane.calls != 1 || !strings.Contains(s.lane.saw, plannedCall) {
				t.Fatalf("the model was asked %d times, want once with the open note: %s", s.lane.calls, s.lane.saw)
			}
			if got := strings.Contains(s.lane.saw, "Hello, "+quotedAsk); got != tc.mail {
				t.Errorf("the model read the mail = %v, want %v", got, tc.mail)
			}
			if got := strings.Contains(s.lane.saw, "Anna wrote: "+quotedAsk); got != tc.task {
				t.Errorf("the model read the task that quotes it = %v, want %v", got, tc.task)
			}
		})
	}
}

// Held rows do not use up the page, so an older open activity still gets read.
func TestHeldMailDoesNotCrowdOutAnOlderOpenActivity(t *testing.T) {
	t.Parallel()
	s := newLineScene(t)
	for range standingline.RecentActivities * 2 {
		held := s.log(t, activities.LogActivityInput{
			Kind: "note", Subject: new("Held"), Body: new("private words"), OccurredAt: new(clocktest.Now(t).UTC()),
		})
		s.setAudience(t, held, "participants")
	}
	if err := s.check(s.note); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.lane.saw, plannedCall) || strings.Contains(s.lane.saw, "private words") {
		t.Errorf("the model read %s, want the open note and no held one", s.lane.saw)
	}
}

// A line written from a mail that was limited later is not shown to the model again.
func TestALineFromMailAModelMayNoLongerReadIsNotSentAgain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		limit  func(*testing.T, *lineScene)
		resent bool
	}{
		"still open": {limit: func(*testing.T, *lineScene) {}, resent: true},
		"held":       {limit: func(t *testing.T, s *lineScene) { t.Helper(); s.setAudience(t, s.mail, "participants") }},
		"from a contact restricted later": {limit: func(t *testing.T, s *lineScene) {
			t.Helper()
			other := integration.SeedLinkedContact(t, s.Env, "ben@kunde.example")
			s.WsExec(t, `UPDATE activity SET archived_at=now() WHERE id=$1`, s.task)
			s.WsExec(t, `DELETE FROM activity_link WHERE activity_id=$1`, s.mail)
			s.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, s.mail, other)
			s.WsExec(t, `INSERT INTO communication_suppression (contact_id, kind, source, captured_by, decided_by_level)
				VALUES ($1, 'processing_restriction', 'manual', 'human:test', 'subject')`, other)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newLineScene(t)
			record := generatedsummary.StandingRecord{EntityType: standingline.KindContact, EntityID: s.contact}
			const written = "Anna named a budget of 40000."
			if err := generatedsummary.SaveStandingLine(s.Admin(), s.Pool, record, generatedsummary.StandingLine{
				Text: written, Evidence: []ids.UUID{s.mail}, Language: "en", Fingerprint: "earlier", WrittenAt: clocktest.Now(t).UTC(),
			}, func(context.Context) (string, error) { return "earlier", nil }); err != nil {
				t.Fatal(err)
			}
			tc.limit(t, s)
			if err := s.check(s.note); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(s.lane.saw, written); s.lane.calls != 1 || got != tc.resent {
				t.Errorf("after %d calls the earlier line was sent = %v, want %v", s.lane.calls, got, tc.resent)
			}
		})
	}
}

// Mail that waits for its privacy check is read once the check clears it.
func TestTheStatusLineReadsAMailOnceItsPrivacyCheckLands(t *testing.T) {
	t.Parallel()
	s := newLineScene(t)
	s.awaitVerdict(t)
	if err := s.check(s.mail); !errors.Is(err, activities.ErrThreadVerdictPending) {
		t.Fatalf("the check of a waiting mail = %v, want it to ask again later", err)
	}
	if strings.Contains(s.lane.saw, quotedAsk) {
		t.Fatalf("the model read a mail whose privacy check is still open: %s", s.lane.saw)
	}
	s.WsExec(t, `UPDATE capture_thread_verdict SET status='cleared' WHERE thread_key=$1`, mailThread)
	if err := s.check(s.mail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.lane.saw, "Hello, "+quotedAsk) {
		t.Errorf("the model never read the cleared mail: %s", s.lane.saw)
	}
	var evidence int
	if err := database.WithTx(s.Admin(), s.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(s.Admin(), `SELECT count(*) FROM standing_line WHERE entity_id=$1`, s.contact).Scan(&evidence)
	}); err != nil || evidence != 1 {
		t.Errorf("the contact keeps %d status lines (%v), want 1", evidence, err)
	}
}
