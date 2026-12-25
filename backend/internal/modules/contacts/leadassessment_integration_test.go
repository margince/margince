// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func (e *promoteConsentEnv) assessmentReader(t *testing.T, at time.Time) context.Context {
	t.Helper()
	actor, ok := principal.Actor(e.ctx)
	if !ok {
		t.Fatal("missing lead reader")
	}
	actor.Permissions.Objects = maps.Clone(actor.Permissions.Objects)
	actor.Permissions.Objects["activity"] = principal.ObjectGrant{Read: true}
	return WithReadInstant(principal.WithActor(e.ctx, actor), at)
}

func (e *promoteConsentEnv) assessmentLead(t *testing.T, email, source string, at time.Time) ids.LeadID {
	t.Helper()
	owner := ids.From[ids.UserKind](e.user)
	row, _, err := e.store.CreateLead(e.ctx, CreateLeadInput{Email: &email, FullName: &email, Source: source, OwnerID: &owner})
	if err != nil {
		t.Fatal(err)
	}
	e.mustExec(t, `UPDATE lead SET created_at=$2 WHERE id=$1`, row.Id, at)
	return ids.From[ids.LeadKind](ids.UUID(row.Id))
}

func (e *promoteConsentEnv) assessmentHome(ctx context.Context, t *testing.T, at time.Time) map[ids.UUID]HomeLead {
	t.Helper()
	out := map[ids.UUID]HomeLead{}
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		rows, err := HomeLeadsTx(ctx, tx, e.user, at, "FALSE")
		for _, row := range rows {
			out[row.ID] = row
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The Home row and leadWroteAgainSQL must agree on a message logged by date alone.
func TestADatedMessageFollowsOurReplyOnlyFromTheNextDateOn(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	const zone = "Asia/Ho_Chi_Minh"
	e.mustExec(t, `INSERT INTO setting (key, value) VALUES ('installation.timezone', to_jsonb($1::text))
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, zone)
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	at := date.AddDate(0, 0, 1)
	ctx := e.assessmentReader(t, at)
	dayBefore := time.Date(2026, 3, 9, 9, 0, 0, 0, loc)
	byDate := func(id ids.ActivityID) { e.mustExec(t, `UPDATE activity SET occurred_precision='day' WHERE id=$1`, id) }
	for name, tc := range map[string]struct {
		replied time.Time
		// second is a later reply of ours, and dated says it is known by its date alone.
		second time.Time
		dated  bool
		// wrote is their message at a known time; without it they wrote on the date.
		wrote time.Time
		again bool
	}{
		"early the same date":               {replied: time.Date(2026, 3, 10, 1, 0, 0, 0, loc)},
		"late the date before":              {replied: time.Date(2026, 3, 9, 23, 0, 0, 0, loc), again: true},
		"after the anchor of noon":          {replied: time.Date(2026, 3, 10, 22, 0, 0, 0, loc)},
		"second reply early the same date":  {replied: dayBefore, second: time.Date(2026, 3, 10, 1, 0, 0, 0, loc)},
		"dated second reply, time on date":  {replied: dayBefore, second: occurredday.Anchor(date), dated: true, wrote: time.Date(2026, 3, 10, 22, 0, 0, 0, loc)},
		"dated second reply, next date on":  {replied: dayBefore, second: occurredday.Anchor(date.AddDate(0, 0, -1)), dated: true, wrote: time.Date(2026, 3, 10, 1, 0, 0, 0, loc), again: true},
		"dated second reply, dated message": {replied: dayBefore, second: occurredday.Anchor(date), dated: true},
	} {
		lead := e.assessmentLead(t, ids.NewV7().String()+"@example.test", "manual", date.AddDate(0, 0, -7))
		e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "outbound", at: tc.replied})
		if !tc.second.IsZero() {
			reply := e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "outbound", at: tc.second})
			if tc.dated {
				byDate(reply)
			}
		}
		if tc.wrote.IsZero() {
			byDate(e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: occurredday.Anchor(date)}))
		} else {
			e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: tc.wrote})
		}
		e.mustExec(t, `UPDATE lead SET first_response_at = $2 WHERE id = $1`, lead, tc.replied)
		row, listed := e.assessmentHome(ctx, t, at)[lead.UUID]
		if !listed || row.LastOutboundAt == nil || row.LastInboundAt == nil {
			t.Fatalf("%s: the reader's Home lacks the lead, our reply or their message: %+v", name, row)
		}
		if got := row.WroteAgain(); got != tc.again {
			t.Errorf("%s: Home says they wrote again %v, want %v", name, got, tc.again)
		}
		view, err := e.store.GetLead(ctx, lead, storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		if view.ReplyDue == nil || *view.ReplyDue != tc.again {
			t.Errorf("%s: the lead page's reply_due is not %v", name, tc.again)
		}
		status := commonapi.LeadAssessmentStatusWaiting
		if tc.again {
			status = commonapi.LeadAssessmentStatusReview
		}
		if row.AssessmentStatus != string(status) || view.AssessmentStatus == nil || *view.AssessmentStatus != status {
			t.Errorf("%s: Home says %q, want %q there and on the lead page", name, row.AssessmentStatus, status)
		}
	}
}

func TestLeadAssessmentDormantFilterMatchesDetailAndHome(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	cutoff := at.Add(-60 * 24 * time.Hour)
	old := cutoff.Add(-time.Second)
	quiet := e.assessmentLead(t, "quiet@example.test", "import", old)
	recent := e.assessmentLead(t, "recent@example.test", "import", cutoff)
	manual := e.assessmentLead(t, "manual@example.test", "manual", old)
	answered := e.assessmentLead(t, "answered@example.test", "import", old)
	e.mustExec(t, `UPDATE lead SET first_response_at=$2 WHERE id=$1`, answered, at)
	for _, kind := range []string{"task", "note"} {
		lead := e.assessmentLead(t, kind+"@example.test", "import", old)
		e.seedLeadTouch(t, lead, kind, "", "human:x", "manual", at)
	}
	e.store.WithLeadReview(func(_ context.Context, _ pgx.Tx, rows []commonapi.Lead) error {
		for i := range rows {
			if ids.UUID(rows[i].Id) == manual.UUID {
				rows[i].AssessmentReason = new("Check the enquiry.")
			}
		}
		return nil
	}, nil)
	home := e.assessmentHome(ctx, t, at)
	if len(home) != 6 {
		t.Fatalf("Home received %d leads", len(home))
	}
	for _, sort := range []*string{nil, new("created_at")} {
		rows, page, err := e.store.ListLeads(ctx, ListLeadsInput{Sort: sort, Status: new("dormant"), Limit: new(1)})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || ids.UUID(rows[0].Id) != quiet.UUID || page.HasMore {
			t.Fatalf("dormant returned %v", rows)
		}
		rows, _, err = e.store.ListLeads(ctx, ListLeadsInput{Sort: sort, Status: new("new")})
		if err != nil || len(rows) != 6 {
			t.Fatalf("new returned %d rows, %v", len(rows), err)
		}
		if sort == nil && ids.UUID(rows[len(rows)-1].Id) != quiet.UUID {
			t.Error("dormant record is ahead of active work")
		}
		for _, row := range rows {
			id := ids.From[ids.LeadKind](ids.UUID(row.Id))
			detail, err := e.store.GetLead(ctx, id, storekit.LiveOnly)
			if err != nil {
				t.Fatal(err)
			}
			want := commonapi.LeadAssessmentStatusReview
			switch id {
			case quiet:
				want = commonapi.LeadAssessmentStatusDormant
			case recent:
				want = commonapi.LeadAssessmentStatusProspect
			case manual:
				want = commonapi.LeadAssessmentStatusProspect
				if row.AssessmentReason == nil || detail.AssessmentReason == nil || *row.AssessmentReason != *detail.AssessmentReason {
					t.Error("missing shared review")
				}
			}
			if row.AssessmentStatus == nil || *row.AssessmentStatus != want || detail.AssessmentStatus == nil || *detail.AssessmentStatus != want || home[id.UUID].AssessmentStatus != string(want) {
				t.Errorf("lead %s list=%v detail=%v Home=%q want %q", id, row.AssessmentStatus, detail.AssessmentStatus, home[id.UUID].AssessmentStatus, want)
			}
		}
	}
}

func TestLeadAssessmentUsesAddressedHumanMailAndVisibleCitations(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	lead := e.assessmentLead(t, "buyer@example.test", "manual", at.Add(-24*time.Hour))
	check := func(want commonapi.LeadAssessmentStatus) HomeLead {
		t.Helper()
		row, err := e.store.GetLead(ctx, lead, storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		home := e.assessmentHome(ctx, t, at)[lead.UUID]
		if row.AssessmentStatus == nil || *row.AssessmentStatus != want || home.AssessmentStatus != string(want) {
			t.Fatalf("read %v and %q want %q", row.AssessmentStatus, home.AssessmentStatus, want)
		}
		return home
	}
	sent := at.Add(-10 * time.Hour)
	e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "outbound", at: sent})
	e.seedEvidenceFrom(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: sent.Add(time.Hour)}, "copy@example.test")
	copyReply := e.seedEvidenceFrom(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: sent.Add(70 * time.Minute)}, "copy@example.test")
	e.mustExec(t, `UPDATE activity SET subject='Automatic reply: proposal' WHERE id=$1`, copyReply)
	first := check(commonapi.LeadAssessmentStatusWaiting)
	if first.LastInboundAt != nil || first.LastOutboundAt == nil || !first.LastOutboundAt.Equal(sent) {
		t.Fatal("a copy counted as an answer")
	}
	mail := func(hours int, subject string) ids.UUID {
		id := e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: sent.Add(time.Duration(hours) * time.Hour)})
		e.mustExec(t, `UPDATE activity SET subject=$2 WHERE id=$1`, id, subject)
		return id.UUID
	}
	formAt := sent.Add(90 * time.Minute)
	e.seedLeadTouchFrom(t, lead, "note", "", "system", "system", formAt, provenance.WebFormSource, provenance.WebFormSourceID(ids.NewV7().String(), ids.NewV7().String()))
	if form := check(commonapi.LeadAssessmentStatusReview); form.LastInboundAt == nil || !form.LastInboundAt.Equal(formAt) {
		t.Fatal("a new web inquiry left the lead waiting")
	}
	mail(2, "Automatic reply: first proposal")
	check(commonapi.LeadAssessmentStatusReview)
	mail(3, "Undeliverable: first proposal")
	check(commonapi.LeadAssessmentStatusReview)
	e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "outbound", at: sent.Add(210 * time.Minute)})
	automatic := mail(4, "Automatic reply: schedule")
	check(commonapi.LeadAssessmentStatusAutomaticReply)
	bounced := mail(5, "Undeliverable: schedule")
	check(commonapi.LeadAssessmentStatusDeliveryFailed)
	reply := mail(6, "I can join on Tuesday")
	hidden := mail(7, "Automatic reply: Tuesday")
	if row := check(commonapi.LeadAssessmentStatusReview); len(row.InboundIDs) == 0 || row.InboundIDs[0] != reply {
		t.Fatal("the later notice displaced the buyer’s reply")
	}
	e.mustExec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, hidden)
	final := check(commonapi.LeadAssessmentStatusReview)
	if len(final.InboundIDs) == 0 || final.InboundIDs[0] != reply || !slices.Equal(final.ActivityIDs, []ids.UUID{reply, bounced, automatic}) || final.LastInboundAt == nil || final.LastActivityAt == nil || !final.LastActivityAt.Equal(*final.LastInboundAt) {
		t.Fatalf("wrong visible evidence: %+v", final)
	}
	mail(8, "Automatic reply: I can join on Tuesday")
	check(commonapi.LeadAssessmentStatusReview)
	mail(9, "Undeliverable: I can join on Tuesday")
	check(commonapi.LeadAssessmentStatusReview)
	if limited, err := e.store.GetLead(e.ctx, lead, storekit.LiveOnly); err != nil || limited.AssessmentStatus != nil || limited.AssessmentReason != nil {
		t.Errorf("reader without activity access received an assessment or error: %v", err)
	}
	if limited := e.assessmentHome(e.ctx, t, at)[lead.UUID]; len(limited.ActivityIDs) > 0 || limited.LastActivityAt != nil || limited.AssessmentStatus != "" {
		t.Error("reader without activity access received citations")
	}
}

func TestLeadAssessmentActiveWorkPrecedesDormantAcrossPages(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	active := e.assessmentLead(t, "request@example.test", "manual", at)
	// A full page of high-scoring historical imports must not displace today's enquiry.
	e.mustExec(t, `INSERT INTO lead (full_name,source,score,captured_by,owner_id,created_at)
        SELECT 'Import ' || n, 'import', 100, 'human:x', $1, $2 FROM generate_series(1, 100) n`, e.user, at.Add(-90*24*time.Hour))
	seen := map[ids.UUID]bool{}
	in := ListLeadsInput{Limit: new(50)}
	for {
		rows, page, err := e.store.ListLeads(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 || (len(seen) == 0 && ids.UUID(rows[0].Id) != active.UUID) {
			t.Fatal("the active enquiry did not lead the queue")
		}
		for _, row := range rows {
			id := ids.UUID(row.Id)
			if seen[id] {
				t.Fatal("cursor repeated a lead")
			}
			seen[id] = true
		}
		if !page.HasMore {
			break
		}
		in.Cursor = &page.NextCursor
	}
	if len(seen) != 101 {
		t.Fatalf("read %d leads across pages", len(seen))
	}
}

func TestLeadAssessmentSeparatesEventTimeFromCaptureTime(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	since := at.Add(-time.Hour)
	lead := e.assessmentLead(t, "appointment@example.test", "import", at.Add(-90*24*time.Hour))
	other := e.assessmentLead(t, "other@example.test", "manual", since)
	future := e.seedEvidence(t, &lead, evidenceSeed{kind: "meeting", at: at.Add(time.Hour)})
	e.mustExec(t, `UPDATE activity SET created_at=$2 WHERE id=$1`, future, since)
	upcoming := e.assessmentHome(ctx, t, at)[lead.UUID]
	if upcoming.AssessmentStatus != "review" || upcoming.LastActivityAt != nil || len(upcoming.ActivityIDs) != 0 {
		t.Fatalf("an upcoming meeting prevents dormancy without becoming a past event: %+v", upcoming)
	}
	occurred := since.Add(-time.Minute)
	captured := since.Add(time.Minute)
	mail := e.seedEvidence(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: occurred})
	e.mustExec(t, `UPDATE activity SET created_at=$2 WHERE id=$1`, mail, captured)
	hidden := e.seedEvidence(t, &other, evidenceSeed{kind: "email", direction: "inbound", at: occurred})
	e.mustExec(t, `UPDATE activity SET audience='participants',created_at=$2 WHERE id=$1`, hidden, captured)
	row := e.assessmentHome(ctx, t, at)[lead.UUID]
	if !slices.Equal(row.ActivityIDs, []ids.UUID{mail.UUID}) || row.LastActivityAt == nil || !row.LastActivityAt.Equal(occurred) || row.LastCaptureAt == nil || !row.LastCaptureAt.Equal(captured) {
		t.Fatalf("expected the late arrival to retain both clocks: %+v", row)
	}
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		changed, err := LeadEvidenceChangedTx(ctx, tx, []ids.UUID{lead.UUID, other.UUID}, since)
		if err == nil && (len(changed) != 1 || !changed[lead.UUID]) {
			t.Errorf("only the lead with late workspace mail should lose its review: %v", changed)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLeadAssessmentReadsADayEntryByItsDate(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	e.mustExec(t, `UPDATE setting SET value = '"UTC"'::jsonb WHERE key = 'installation.timezone'`)
	year, month, day := clocktest.Now(t).UTC().Date()
	anchor := time.Date(year, month, day, 12, 0, 0, 0, time.UTC)
	dated := func(email string, seed evidenceSeed) ids.LeadID {
		lead := e.assessmentLead(t, email, "manual", anchor.Add(-48*time.Hour))
		seed.at = anchor
		id := e.seedEvidence(t, &lead, seed)
		e.mustExec(t, `UPDATE activity SET occurred_precision='day' WHERE id=$1`, id)
		return lead
	}
	reply := dated("morning@example.test", evidenceSeed{kind: "email", direction: "inbound"})
	meeting := dated("meeting@example.test", evidenceSeed{kind: "meeting", meetingStatus: "held"})

	morning := anchor.Add(-4 * time.Hour)
	row := e.assessmentHome(e.assessmentReader(t, morning), t, morning)[reply.UUID]
	if row.LastInboundAt == nil || !row.LastInboundAt.Equal(anchor) || row.LastActivityAt == nil || len(row.ActivityIDs) != 1 || len(row.InboundIDs) != 1 {
		t.Fatalf("a reply dated today is not yet counted before noon UTC: %+v", row)
	}
	afternoon := anchor.Add(time.Hour)
	if row := e.assessmentHome(e.assessmentReader(t, afternoon), t, afternoon)[meeting.UUID]; row.LastActivityAt == nil || len(row.ActivityIDs) != 1 {
		t.Fatalf("a held meeting dated today is not counted once its date has begun: %+v", row)
	}
}

func TestLeadAssessmentArchiveChecksTheReviewedLeadUnderLock(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	reason := ids.NewV7()
	e.mustExec(t, `INSERT INTO lead_disqualify_reason (id,label) VALUES ($1,$2)`, reason, reason.String())
	old := at.Add(-90 * 24 * time.Hour)
	quiet := e.assessmentLead(t, "archive@example.test", "import", old)
	active := e.assessmentLead(t, "active@example.test", "import", old)
	review := func(id ids.LeadID) DisqualifyLeadInput {
		t.Helper()
		row, err := e.store.GetLead(ctx, id, storekit.LiveOnly)
		if err != nil || row.Version == nil || row.AssessmentStatus == nil || *row.AssessmentStatus != commonapi.LeadAssessmentStatusDormant {
			t.Fatalf("review %s: %+v %v", id, row, err)
		}
		return DisqualifyLeadInput{ReasonID: &reason, DormantVersion: row.Version}
	}
	in := review(quiet)
	if _, err := e.store.DisqualifyLead(e.ctx, quiet, in); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("reader without activity grant: %v", err)
	}
	changed := review(active)
	e.seedLeadTouch(t, active, "task", "", "human:x", "manual", at.Add(time.Hour))
	if _, err := e.store.DisqualifyLead(ctx, active, changed); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("new task did not block archive: %v", err)
	}
	if _, err := e.store.GetLead(ctx, active, storekit.LiveOnly); err != nil {
		t.Errorf("changed lead left the active list: %v", err)
	}
	stale := in
	stale.DormantVersion = new(*in.DormantVersion + 1)
	if _, err := e.store.DisqualifyLead(ctx, quiet, stale); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("stale version did not block archive: %v", err)
	}
	missing := in
	missing.ReasonID = nil
	if _, err := e.store.DisqualifyLead(ctx, quiet, missing); err == nil {
		t.Error("missing reason did not block archive")
	}
	row, err := e.store.DisqualifyLead(ctx, quiet, in)
	if err != nil || row.ArchivedAt == nil || row.Status != commonapi.LeadStatusDisqualified || row.DisqualifyReasonId == nil || ids.UUID(*row.DisqualifyReasonId) != reason {
		t.Fatalf("reviewed archive: %+v %v", row, err)
	}
	if _, err := e.store.DisqualifyLead(ctx, quiet, in); !errors.Is(err, apperrors.ErrVersionSkew) {
		t.Errorf("stale batch claimed another user's archive: %v", err)
	}
}

func TestLeadAssessmentKeepsUpcomingBookingsSeparateFromPastActivity(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).UTC().Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	lead := e.assessmentLead(t, "host@example.test", "manual", at.Add(-24*time.Hour))
	e.seedEvidence(t, &lead, evidenceSeed{kind: "meeting", meetingStatus: "booked", at: at.AddDate(0, 0, 60)})
	e.seedEvidence(t, &lead, evidenceSeed{kind: "meeting", meetingStatus: "canceled", at: at.AddDate(0, 0, 1)})
	if meeting := e.assessmentHome(ctx, t, at)[lead.UUID].UpcomingMeeting; meeting != nil {
		t.Fatalf("canceled or outside review window: %v", meeting)
	}
	day := at.Truncate(24*time.Hour).Add(12*time.Hour).AddDate(0, 0, 7)
	next := e.seedEvidence(t, &lead, evidenceSeed{kind: "meeting", meetingStatus: "booked", at: day})
	e.mustExec(t, `UPDATE activity SET occurred_precision='day' WHERE id=$1`, next.UUID)
	home := e.assessmentHome(ctx, t, at)[lead.UUID]
	if home.UpcomingMeeting == nil || *home.UpcomingMeeting != next.UUID || home.LastActivityAt != nil || len(home.InboundIDs) != 0 {
		t.Fatalf("booking %v, last touch %v, inbound %v", home.UpcomingMeeting, home.LastActivityAt, home.InboundIDs)
	}
}

func TestSharedThreadDoesNotStartAReplyClock(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	now := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, now)
	for i, tc := range []struct {
		role, subject string
		age           time.Duration
		shared        bool
	}{
		{"to", "Project update", time.Hour, true},
		{"cc", "Project update", time.Hour, false},
		{"to", "Automatic reply: project", time.Hour, false},
		{"to", "Undeliverable: project", time.Hour, false},
		{"to", "Old update", 61 * 24 * time.Hour, false},
	} {
		address := fmt.Sprintf("party%d@example.test", i)
		lead := e.assessmentLead(t, address, "import", now.Add(-100*24*time.Hour))
		at := now.Add(-tc.age)
		id := e.seedEvidenceFrom(t, &lead, evidenceSeed{kind: "email", direction: "inbound", at: at}, "sender@example.test")
		e.mustExec(t, `UPDATE activity SET subject=$2 WHERE id=$1`, id, tc.subject)
		e.mustExec(t, `INSERT INTO activity_participant (activity_id,address,role) VALUES ($1,$2,$3)`, id, address, tc.role)
		item, ok := e.assessmentHome(ctx, t, now)[lead.UUID]
		if !ok {
			t.Fatalf("%s %s: lead missing", tc.role, tc.subject)
		}
		if (item.SharedEmailPrecision != nil) != tc.shared || tc.shared && *item.SharedEmailPrecision != "instant" {
			t.Errorf("%s %s: unexpected shared email precision %v", tc.role, tc.subject, item.SharedEmailPrecision)
		}
		if item.LastInboundAt != nil || item.LastOutboundAt != nil || item.OwesReply || (item.SharedEmailAt != nil) != tc.shared {
			t.Errorf("%s %s: visible %t, shared %v, inbound %v, outbound %v, owes reply %t", tc.role, tc.subject, ok, item.SharedEmailAt, item.LastInboundAt, item.LastOutboundAt, item.OwesReply)
		}
	}
}

func TestPersonalLeadOrderFallsBackAndRejectsAChangedSequence(t *testing.T) {
	t.Parallel()
	e := setupPromoteConsent(t)
	at := clocktest.Now(t).Truncate(time.Second)
	ctx := e.assessmentReader(t, at)
	first := e.assessmentLead(t, "first@example.test", "manual", at.Add(-time.Hour))
	second := e.assessmentLead(t, "second@example.test", "manual", at)
	in := ListLeadsInput{OwnerID: new(ids.From[ids.UserKind](e.user)), Limit: new(1)}
	e.store.WithLeadReview(nil, func(ctx context.Context, tx pgx.Tx, _ ids.UUID, _ time.Time) ([]ids.UUID, error) {
		_, err := tx.Exec(ctx, "SELECT 1/0")
		return nil, err
	})
	page, more, err := e.store.ListLeads(ctx, in)
	if err != nil || len(page) != 1 || !more.HasMore {
		t.Fatalf("lost the page on a failed read: %+v %v", page, err)
	}
	order := []ids.UUID{second.UUID, first.UUID}
	var unavailable error
	e.store.WithLeadReview(nil, func(context.Context, pgx.Tx, ids.UUID, time.Time) ([]ids.UUID, error) { return order, unavailable })
	fallback := in
	fallback.Cursor = &more.NextCursor
	rest, _, err := e.store.ListLeads(ctx, fallback)
	if err != nil || len(rest) != 1 || page[0].Id == rest[0].Id {
		t.Fatalf("fallback crossed orders: %+v %v", rest, err)
	}
	page, more, err = e.store.ListLeads(ctx, in)
	if err != nil || len(page) != 1 || ids.UUID(page[0].Id) != second.UUID || !more.HasMore {
		t.Fatalf("personal page: %+v %v", page, err)
	}
	in.Cursor = &more.NextCursor
	unavailable = errors.New("order unavailable")
	if _, _, err = e.store.ListLeads(ctx, in); !errors.Is(err, unavailable) {
		t.Fatalf("transient failure: %v", err)
	}
	unavailable = nil
	slices.Reverse(order)
	if _, _, err = e.store.ListLeads(ctx, in); !errors.As(err, new(*storekit.MalformedCursorError)) {
		t.Fatalf("changed order accepted: %v", err)
	}
}
