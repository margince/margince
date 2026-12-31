// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The Leads section of GET /home/deals: which leads a seller sees, in which
// order, and which of them Home folds into one line.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// leadWorld is a workspace with seeded leads, read at one fixed instant.
type leadWorld struct {
	t     *testing.T
	e     *integration.Env
	owner *pgx.Conn
	now   time.Time
}

func newLeadWorld(t *testing.T) *leadWorld {
	t.Helper()
	return leadWorldAt(t, integration.Setup(t), clocktest.Now(t).UTC().Truncate(time.Second))
}

func leadWorldAt(t *testing.T, e *integration.Env, now time.Time) *leadWorld {
	e.WsExec(t, `INSERT INTO setting (key, value) VALUES
		('contacts.first_response_enabled', 'true'::jsonb),
		('contacts.first_response_target_minutes', to_jsonb(60::int))
	 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	return &leadWorld{t: t, e: e, owner: integration.OwnerConn(t), now: now}
}

// seller reads and updates leads as the user does, in the team scope.
func (w *leadWorld) seller(user ids.UUID) context.Context {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["lead"] = principal.ObjectGrant{Read: true, Update: true}
	return w.e.As(user, []ids.UUID{w.e.Team1}, perms)
}

// maskedSeller is seller with a role that always withholds the given lead fields.
func (w *leadWorld) maskedSeller(user ids.UUID, fields ...string) context.Context {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["lead"] = principal.ObjectGrant{Read: true, Update: true}
	for _, field := range fields {
		perms.FieldMasks = append(perms.FieldMasks, principal.FieldMask{Object: "lead", Field: field, Condition: principal.MaskAlways})
	}
	return w.e.As(user, []ids.UUID{w.e.Team1}, perms)
}

func (w *leadWorld) leadRecord(name string, owner *ids.UUID, minutesAgo, score int) ids.UUID {
	w.t.Helper()
	id := ids.NewV7()
	created := w.now.Add(-time.Duration(minutesAgo) * time.Minute)
	email := fmt.Sprintf("%s@example.test", id)
	if _, err := w.owner.Exec(context.Background(),
		`INSERT INTO lead (id, full_name, email, status, source, captured_by, owner_id, created_at, score)
		 VALUES ($1, $2, $3, 'new', 'inbound', 'human:x', $4, $5, $6)`, id, name, email, owner, created, score); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// The second inbound message makes the reply clock independent of recency.
func (w *leadWorld) lead(name string, owner *ids.UUID, minutesAgo, score int) ids.UUID {
	w.t.Helper()
	id := w.leadRecord(name, owner, minutesAgo, score)
	email := w.emailOf(id)
	created := w.now.Add(-time.Duration(minutesAgo) * time.Minute)
	w.mailWith(id, "inbound", email, &created, nil)
	if latest := w.now.Add(-2 * time.Minute); created.Before(latest) {
		w.mailWith(id, "inbound", email, &latest, nil)
	}
	return id
}

func (w *leadWorld) emailOf(lead ids.UUID) string {
	w.t.Helper()
	var email string
	if err := w.owner.QueryRow(context.Background(), `SELECT email FROM lead WHERE id = $1`, lead).Scan(&email); err != nil {
		w.t.Fatal(err)
	}
	return email
}

// mailWith logs one email on the lead with its counterparty, at an instant when
// given, and with participants (role to address) when given.
func (w *leadWorld) mailWith(lead ids.UUID, direction, counterparty string, at *time.Time, parties map[string]string) {
	w.t.Helper()
	act, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new("Enquiry"), Direction: &direction, OccurredAt: at, CounterpartyEmail: counterparty,
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	for role, address := range parties {
		if _, err := w.owner.Exec(context.Background(),
			`INSERT INTO activity_participant (activity_id, address, role) VALUES ($1, $2, $3)`, act.Id, address, role); err != nil {
			w.t.Fatal(err)
		}
	}
}

// answer stamps the first response, as the reply subscriber does.
func (w *leadWorld) answer(lead ids.UUID) {
	w.t.Helper()
	if _, err := w.owner.Exec(context.Background(), `UPDATE lead SET first_response_at = $2 WHERE id = $1`, lead, w.now.Add(-time.Minute)); err != nil {
		w.t.Fatal(err)
	}
}

func (w *leadWorld) home(ctx context.Context) briefapi.HomeDeals {
	w.t.Helper()
	svc := compose.NewAttentionService(w.e.Pool, approvals.NewService(w.e.DB()), func() time.Time { return w.now })
	out, err := svc.HomeDeals(ctx)
	if err != nil {
		w.t.Fatalf("reading Home: %v", err)
	}
	return out
}

func leadNames(rows []briefapi.HomeLeadRow) []string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.Name)
	}
	return names
}

func sameNames(t *testing.T, got []string, want ...string) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("leads = %v, want %v", got, want)
	}
}

func TestHomeLeadsShowTheSellersOwnAndTheOverdueUnassigned(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.lead("Mine", &w.e.Rep1, 10, 50)
	w.lead("Colleagues", &w.e.Rep3, 120, 50)
	w.lead("Pool overdue", nil, 61, 50)
	w.lead("Pool still within target", nil, 5, 50)
	for _, seat := range []ids.UUID{w.e.Rep1, w.e.Rep2} {
		out := w.home(w.seller(seat))
		got := leadNames(out.Leads.Rows)
		if seat == w.e.Rep1 {
			sameNames(t, got, "Pool overdue", "Mine")
		} else {
			sameNames(t, got, "Pool overdue")
		}
		for _, row := range out.Leads.Rows {
			if row.Name == "Pool overdue" && (!row.Unassigned || row.Reply == nil || row.Reply.State != briefapi.HomeLeadReplyStateBreached) {
				t.Errorf("the pool lead is %+v, want unassigned with a breached reply", row)
			}
		}
	}
}

func TestHomeLeadsOrderWaitingFirstThenDueAttemptsThenScore(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.lead("Cold with 5 minutes left", &w.e.Rep1, 55, 10)
	w.lead("Hot with 30 minutes left", &w.e.Rep1, 30, 95)
	w.lead("Overdue", &w.e.Rep1, 90, 20)
	// Due now, not later. An hour ahead crosses midnight in the seller's zone
	// for an hour each day, and a task due tomorrow is rightly not on Home.
	due := w.now
	for name, score := range map[string]int{"Attempt low": 30, "Attempt high": 90} {
		id := w.lead(name, &w.e.Rep1, 600, score)
		w.answer(id)
		if _, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
			Kind: "task", Subject: new("Call " + name), Body: new("Ask about the budget for " + name), DueAt: &due, AssigneeID: new(ids.From[ids.UserKind](w.e.Rep1)),
			Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	out := w.home(w.seller(w.e.Rep1))
	sameNames(t, leadNames(out.Leads.Rows), "Overdue", "Cold with 5 minutes left", "Hot with 30 minutes left", "Attempt high", "Attempt low")
	for _, row := range out.Leads.Rows[3:] {
		if row.NextAttempt == nil || row.NextAttempt.Instructions == nil || *row.NextAttempt.Instructions != "Ask about the budget for "+row.Name {
			t.Errorf("missing or mismatched instructions for %s: %+v", row.Name, row.NextAttempt)
		}
	}
	for _, row := range w.home(w.maskedSeller(w.e.Rep1, "next_task_subject")).Leads.Rows {
		if row.NextAttempt != nil && (row.NextAttempt.Instructions != nil || row.NextAttempt.Subject != nil) {
			t.Error("masked task text reached the lead card")
		}
	}
	if got := out.Counts.LeadsNeedYou; got != 5 {
		t.Errorf("leads_need_you = %d, want 5", got)
	}
}

func TestHomeLeadsNeverCapTheLeadsDueTodayAndFoldTheRest(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	for i := range 12 {
		w.lead(fmt.Sprintf("Waiting %02d", i), &w.e.Rep1, 10+i, 50)
	}
	for i := range 3 {
		w.answer(w.lead(fmt.Sprintf("Answered %d", i), &w.e.Rep1, 600, 50))
	}
	out := w.home(w.seller(w.e.Rep1))
	if len(out.Leads.Rows) != 12 {
		t.Errorf("%d rows, want the twelve leads that wait for a reply", len(out.Leads.Rows))
	}
	if out.Leads.Folded == nil || out.Leads.Folded.Count != 3 {
		t.Errorf("folded = %+v, want a line for 3 leads", out.Leads.Folded)
	}
}

func TestHomeLeadsOfferThePoolToTheSDRTeamOnly(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.lead("Pool overdue", nil, 61, 50)
	w.lead("Mine", &w.e.AdminUser, 10, 50)
	// The admin seat reads and updates leads but sits in no team.
	out := w.home(w.seller(w.e.AdminUser))
	sameNames(t, leadNames(out.Leads.Rows), "Mine")
	sameNames(t, leadNames(w.home(w.seller(w.e.Rep1)).Leads.Rows), "Pool overdue")
}

func TestHomeLeadsReadThePoolWithinTheReadersRowScope(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	for i := range 3 {
		w.lead(fmt.Sprintf("Pool %d", i), nil, 61+i, 50)
	}
	// Ownerless leads are visible at every tier, so the cap cannot starve a reader of them.
	got := leadNames(w.home(w.seller(w.e.Rep2)).Leads.Rows)
	if len(got) != 3 {
		t.Errorf("pool leads = %v, want all 3", got)
	}
}

func TestHomeLeadsWithholdWhatTheReadersRoleMasks(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.lead("Secret name", &w.e.Rep1, 10, 90)
	out := w.home(w.maskedSeller(w.e.Rep1, "full_name", "score"))
	if len(out.Leads.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(out.Leads.Rows))
	}
	row := out.Leads.Rows[0]
	if row.Name == "Secret name" || row.Score != 0 {
		t.Errorf("row = name %q score %d, want the masked name and score withheld", row.Name, row.Score)
	}
	if unmasked := w.home(w.seller(w.e.Rep1)).Leads.Rows[0]; unmasked.Name != "Secret name" || unmasked.Score != 90 {
		t.Errorf("unmasked row = %q %d, want the name and score", unmasked.Name, unmasked.Score)
	}
}

func TestHomeLeadRowShowsTheLeadsNumberUnlessTheRolesMaskWithholdsIt(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	id := w.lead("Called lead", &w.e.Rep1, 10, 50)
	if _, err := w.owner.Exec(context.Background(), `UPDATE lead SET phone = '+4930333333' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	shown := w.home(w.seller(w.e.Rep1)).Leads.Rows[0].Channels
	if !shown.Call || shown.Phone == nil || *shown.Phone != "+4930333333" {
		t.Errorf("channels = %+v, want the call means and the number", shown)
	}
	masked := w.home(w.maskedSeller(w.e.Rep1, "phone")).Leads.Rows[0].Channels
	if masked.Phone != nil {
		t.Errorf("the masked number %q is on the row", *masked.Phone)
	}
}

func TestHomeLeadsExcludeOnlyShownContactsBeforeCounting(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	reader := w.e.Rep1
	shown := w.lead("On the deal", &reader, 10, 50)
	other := w.lead("Other contact", &reader, 10, 40)
	plain := w.lead("No contact", &reader, 10, 30)
	// An imported lead can share an address with a contact created before the uniqueness check.
	contact := w.e.SeedThreadContact(t, "Shown", "shown@example.test")
	w.e.SeedThreadContact(t, "Not shown", "other@example.test")
	w.e.WsExec(t, `UPDATE lead SET email=@email WHERE id=@id`, pgx.NamedArgs{"id": shown, "email": "shown@example.test"})
	w.e.WsExec(t, `UPDATE lead SET email=@email WHERE id=@id`, pgx.NamedArgs{"id": other, "email": "other@example.test"})
	for _, ctx := range []context.Context{w.seller(reader), w.maskedSeller(reader, "score")} {
		page := contacts.LeadCardWindow{ShownContacts: []ids.UUID{contact.UUID}}
		if err := w.e.DB().Tx(ctx, func(tx pgx.Tx) error {
			rows, err := page.ReadTx(ctx, tx, reader, w.now, "FALSE")
			if err != nil {
				return err
			}
			if len(rows) != 2 || rows[0].ID != other || rows[1].ID != plain || page.Folded != 0 || page.Dormant != 0 {
				t.Errorf("got %d leads, folded %d dormant %d, want the unrelated pair", len(rows), page.Folded, page.Dormant)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHomeLeadsKeepALeadWhoIsOnlyAStakeholderOfADeal(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	pipeline, open, _ := integration.DealFixture(t, w.e)
	deal := w.e.SeedDeal(t, "Rollout", pipeline, open, &w.e.Rep1)
	address := "stakeholder@example.test"
	contact := w.e.SeedThreadContact(t, "A stakeholder", address)
	if _, err := w.e.Contacts.CreateRelationship(w.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &contact, DealID: new(ids.From[ids.DealKind](deal)), Source: "manual",
	}); err != nil {
		t.Fatal(err)
	}
	// A lead made before the contact existed, which the lead doors would refuse today.
	lead := w.lead("Stakeholder lead", &w.e.Rep1, 10, 50)
	if _, err := w.owner.Exec(context.Background(), `UPDATE lead SET email = $2 WHERE id = $1`, lead, address); err != nil {
		t.Fatal(err)
	}
	w.e.WsExec(t, `UPDATE activity SET counterparty_email=$2 WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id=$1)`, lead, address)
	// The deal row shows no contact here, so the lead is not "under the deal".
	sameNames(t, leadNames(w.home(w.seller(w.e.Rep1)).Leads.Rows), "Stakeholder lead")
}

// repliedLead is a lead that wrote in three hours ago and has its first reply stamped.
func (w *leadWorld) repliedLead(name string) ids.UUID {
	w.t.Helper()
	id := w.lead(name, &w.e.Rep1, 300, 50)
	if _, err := w.owner.Exec(context.Background(),
		`UPDATE activity SET occurred_at = $2 WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id = $1)`, id, w.now.Add(-3*time.Hour)); err != nil {
		w.t.Fatal(err)
	}
	w.answer(id)
	return id
}

func (w *leadWorld) waitingNames() []string {
	w.t.Helper()
	var names []string
	if waiting := w.home(w.seller(w.e.Rep1)).Leads.Waiting; waiting != nil {
		for _, lead := range *waiting {
			names = append(names, lead.Name)
		}
	}
	return names
}

func TestHomeLeadsShowAReplySentTodayAsWaitingAndNotAsARow(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	id := w.repliedLead("Replied to")
	// Sent now: an hour back lands on yesterday in the first hour after midnight.
	sent := w.now
	w.mailWith(id, "outbound", w.emailOf(id), &sent, nil)
	out := w.home(w.seller(w.e.Rep1))
	sameNames(t, leadNames(out.Leads.Rows))
	sameNames(t, w.waitingNames(), "Replied to")
	if out.Leads.Folded != nil {
		t.Errorf("folded = %+v, want nothing: a lead is waiting or folded, never both", out.Leads.Folded)
	}
	if got := out.Counts.LeadsNeedYou; got != 0 {
		t.Errorf("leads_need_you = %d, want 0", got)
	}
}

func TestHomeLeadsDoNotCountAMailTheLeadOnlyWasCopiedOnOrThatWentToSomeoneElse(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	sent := w.now.Add(-time.Hour)
	other := "someone@else.test"

	copied := w.repliedLead("Copied")
	w.mailWith(copied, "outbound", "", &sent, map[string]string{"to": other, "cc": w.emailOf(copied)})
	wrongRecipient := w.repliedLead("Wrong recipient")
	w.mailWith(wrongRecipient, "outbound", other, &sent, nil)
	// The inbound mail is from a colleague of the lead. The lead has not written in,
	// so the reply to it does not make the lead wait.
	wrongSender := w.lead("Wrong sender", &w.e.Rep1, 300, 50)
	if _, err := w.owner.Exec(context.Background(),
		`UPDATE activity SET counterparty_email = $2, occurred_at = $3 WHERE id IN (SELECT activity_id FROM activity_link WHERE lead_id = $1)`,
		wrongSender, other, w.now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	w.answer(wrongSender)
	w.mailWith(wrongSender, "outbound", w.emailOf(wrongSender), &sent, nil)

	sameNames(t, w.waitingNames())
}

func TestHomeLeadHistoryRespectsTitleMask(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	id := ids.NewV7()
	if _, err := w.owner.Exec(context.Background(), `INSERT INTO lead (id, full_name, title, email, status, source, captured_by, owner_id, created_at, score)
 VALUES ($1, 'Ari Example', 'Director', 'ari@example.org', 'new', 'import', 'human:x', $2, $3, 15)`, id, w.e.Rep1, w.now.AddDate(0, 0, -2)); err != nil {
		t.Fatal(err)
	}
	if err := contacts.NewStore(w.e.DB()).RecomputeLeadScore(w.seller(w.e.Rep1), ids.From[ids.LeadKind](id), w.now); err != nil {
		t.Fatal(err)
	}
	section := w.home(w.seller(w.e.Rep1)).Leads
	if section.Prospects != nil || section.Folded == nil {
		t.Fatal("a title became a recommendation")
	}
	visible := section.Folded.Entries
	if visible == nil || len(*visible) != 1 || (*visible)[0].Title == nil || *(*visible)[0].Title != "Director" {
		t.Fatalf("visible = %+v", visible)
	}
	if row := (*visible)[0]; row.Score != 10 || row.ScoreReason == nil || *row.ScoreReason != "department_lead_title" {
		t.Fatalf("missing title score and explanation: %+v", row)
	}
	detail, err := contacts.NewStore(w.e.DB()).GetLead(w.maskedSeller(w.e.Rep1, "title"), ids.From[ids.LeadKind](id), storekit.LiveOnly)
	if err != nil || detail.Title != nil || detail.ScoreReason != nil || detail.Score != 10 {
		t.Fatalf("title mask on the record: reason %v, score %d, err %v", detail.ScoreReason, detail.Score, err)
	}
	hidden := w.home(w.maskedSeller(w.e.Rep1, "score")).Leads.Folded.Entries
	if hidden == nil || len(*hidden) != 1 || (*hidden)[0].ScoreHidden == nil || !*(*hidden)[0].ScoreHidden || (*hidden)[0].ScoreReason != nil {
		t.Fatalf("score should be hidden: %+v", hidden)
	}
	masked := w.home(w.maskedSeller(w.e.Rep1, "title")).Leads.Folded.Entries
	if masked == nil || len(*masked) != 1 || (*masked)[0].Title != nil || (*masked)[0].ScoreReason != nil {
		t.Fatalf("masked = %+v", masked)
	}
}

func TestHomeLeadsKeepEnquiriesAndRankQuietCardsBeforeTheCut(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	w.e.WsExec(t, `INSERT INTO lead(full_name,status,source,captured_by,owner_id,score,created_at)
 SELECT 'Quiet '||i,'new','manual','human:test',$1,i%100,$2 FROM generate_series(1,300)i`, w.e.Rep1, w.now)
	w.e.WsExec(t, `INSERT INTO lead(full_name,status,source,captured_by,owner_id,score,created_at)
 SELECT 'Old '||i,'new','import','human:test',$1,100,$2::timestamptz-interval '5 years' FROM generate_series(1,120)i`, w.e.Rep1, w.now)
	pool := w.lead("Needs an answer", nil, 90, 0)
	ctx := w.seller(w.e.Rep1)
	leads := w.home(ctx).Leads
	sameNames(t, leadNames(leads.Rows), "Needs an answer")
	if leads.DormantCount == nil || *leads.DormantCount != 120 {
		t.Fatalf("dormant count %v", leads.DormantCount)
	}
	if leads.Folded == nil || leads.Folded.Count != 300 || leads.Folded.Entries == nil || len(*leads.Folded.Entries) != contacts.QuietCardLimit {
		t.Fatalf("quiet leads: %+v", leads.Folded)
	}
	expected, err := w.owner.Query(ctx, `SELECT id FROM lead WHERE owner_id=$1 AND source='manual' ORDER BY score DESC, created_at DESC,id LIMIT $2`, w.e.Rep1, contacts.QuietCardLimit)
	if err != nil {
		t.Fatal(err)
	}
	idsInOrder, err := pgx.CollectRows(expected, pgx.RowTo[ids.UUID])
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range *leads.Folded.Entries {
		if ids.UUID(row.Id) != idsInOrder[i] {
			t.Fatalf("unexpected lead at position %d", i)
		}
	}
	versions := dayVersions{e: w.e, seats: map[string]ids.UUID{"seller": w.e.Rep1}}
	before := versions.read(t)
	w.e.WsExec(t, `UPDATE lead SET industry='Software' WHERE id=$1`, pool)
	if len(moved(before, versions.read(t))) != 1 {
		t.Fatal("cached claim would send a stale If-Match")
	}
}

func TestHomeLeadsFutureTaskRespectsSubjectMask(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	id := w.leadRecord("Later", &w.e.Rep1, 600, 50)
	due := w.now.Add(48 * time.Hour).Truncate(time.Microsecond)
	if _, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: new("Confirm pilot volume"), Body: new("Ask for the number of sites"), DueAt: &due, AssigneeID: new(ids.From[ids.UserKind](w.e.Rep1)),
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}},
	}); err != nil {
		t.Fatal(err)
	}
	attempt := func(home briefapi.HomeDeals) *briefapi.HomeLeadAttempt {
		t.Helper()
		fold := home.Leads.Folded
		if fold == nil || fold.Entries == nil || len(*fold.Entries) != 1 {
			t.Fatal("expected one future lead")
		}
		return (*fold.Entries)[0].NextAttempt
	}
	row := attempt(w.home(w.seller(w.e.Rep1)))
	if row == nil || row.Subject == nil || *row.Subject != "Confirm pilot volume" || row.At == nil || !row.At.Equal(due) {
		t.Fatalf("missing future task: %+v", row)
	}
	if row.Instructions != nil {
		t.Fatal("a future task outside today’s Worklist exposed its body")
	}
	masked := attempt(w.home(w.maskedSeller(w.e.Rep1, "next_task_subject")))
	if masked != nil && (masked.Subject != nil || masked.Instructions != nil) {
		t.Fatal("masked task text reached a future lead")
	}
}

func TestHomeLeadsNameNoTaskWhoseMailIsHidden(t *testing.T) {
	t.Parallel()
	w := newLeadWorld(t)
	id := w.leadRecord("Quoted", &w.e.Rep1, 600, 50)
	links := []activities.ActivityLinkInput{{EntityType: "lead", EntityID: id}}
	mail, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
		Kind: "email", Subject: new("Budget"), Direction: new("outbound"), CounterpartyEmail: w.emailOf(id), ThreadKey: "quoted", Links: links,
	})
	if err != nil {
		t.Fatal(err)
	}
	source := ids.UUID(mail.Id)
	if _, _, err := w.e.Activities.LogActivity(w.e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: new("Offer for 40000"), DueAt: new(w.now.Add(-time.Hour)), AssigneeID: new(ids.From[ids.UserKind](w.e.Rep1)),
		SourceActivityID: &source, Links: links,
	}); err != nil {
		t.Fatal(err)
	}
	named := func() bool {
		t.Helper()
		text, err := json.Marshal(w.home(w.seller(w.e.Rep1)).Leads)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), id.String()) {
			t.Fatalf("the lead left Home: %s", text)
		}
		return strings.Contains(string(text), "Offer for 40000")
	}
	if !named() {
		t.Fatal("Home names no task made from a readable mail")
	}
	if _, err := w.owner.Exec(context.Background(), `UPDATE activity SET hidden_at = now() WHERE id = $1`, source); err != nil {
		t.Fatal(err)
	}
	if named() {
		t.Fatal("Home names a task made from a hidden mail")
	}
}
