// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The rows of the issue's table for GET /home/deals that need mail and tasks.

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeMail files mail from a buyer to Rep1 the way capture does and classifies
// it as asking for something.
type homeMail struct {
	t       *testing.T
	e       *integration.Env
	owner   ids.UUID
	contact ids.UUID
	judge   context.Context
	serial  int
}

func newHomeMail(t *testing.T, e *integration.Env, owner ids.UUID) *homeMail {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO capture_connection (user_id, provider, mail_posture, account_label) VALUES ($1, 'gmail', 'shared', (SELECT email FROM app_user WHERE id=$1))`, owner)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return &homeMail{
		t: t, e: e, owner: owner, contact: e.SeedContact(t, "The buyer", &owner),
		judge: principal.WithActor(e.Admin(), principal.Principal{Type: principal.PrincipalSystem, ID: "system:owed_verdict", Permissions: principal.Permissions{RowScope: principal.RowScopeAll}}),
	}
}

func (m *homeMail) ask(deal ids.UUID, body string, sentAt time.Time) ids.UUID {
	m.t.Helper()
	m.serial++
	receiver := scalar[string](m.t, m.e, `SELECT email FROM app_user WHERE id = $1`, m.owner)
	raw := []byte(strings.Join([]string{
		"From: buyer@customer.test", "To: " + receiver,
		"Subject: Quote " + fmt.Sprint(m.serial), fmt.Sprintf("Message-ID: <home-%d@customer.test>", m.serial),
		"Date: " + sentAt.Format(time.RFC1123Z), "Content-Type: text/plain; charset=utf-8; format=flowed", "", body,
	}, "\r\n"))
	message := captureThrough(m.t, m.e, "gmail", m.owner, receiver, raw)
	integration.LinkActivity(m.t, integration.OwnerConn(m.t), message, "contact", m.contact)
	integration.LinkActivity(m.t, integration.OwnerConn(m.t), message, "deal", deal)
	if _, err := m.e.LabelCapture(m.judge, message, "commitment"); err != nil {
		m.t.Fatal(err)
	}
	if _, err := m.e.Activities.SetOwedVerdict(m.judge, message, activities.OwedVerdictAsksUs, "prompts-test", sentAt); err != nil {
		m.t.Fatal(err)
	}
	return message
}

func (m *homeMail) classify(now time.Time) {
	m.t.Helper()
	classifier := compose.NewOwedClassifier(m.e.Pool, nil, func() time.Time { return now.Add(-time.Hour) }, slog.New(slog.DiscardHandler))
	if err := classifier.RunWorkspace(m.judge, 0); err != nil {
		m.t.Fatal(err)
	}
}

func homeDealsAt(t *testing.T, e *integration.Env, perms principal.Permissions, now time.Time) briefapi.HomeDeals {
	t.Helper()
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	out, err := svc.HomeDeals(e.As(e.Rep1, []ids.UUID{e.Team1}, perms))
	if err != nil {
		t.Fatalf("reading Home's deals: %v", err)
	}
	return out
}

func subjectIs(item briefapi.WorklistItem, id ids.UUID) bool {
	return item.Subject != nil && ids.UUID(item.Subject.Id) == id
}

func ownerTask(t *testing.T, e *integration.Env, deal ids.UUID, assignee ids.UUID, subject string, due time.Time) {
	t.Helper()
	who := ids.From[ids.UserKind](assignee)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &subject, DueAt: &due, Source: "manual", AssigneeID: &who,
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestHomeDealsRowsFromTheIssueTable(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)

	both := e.SeedDeal(t, "Task and mail", pipeline, open, &e.Rep1)
	ownerTask(t, e, both, e.Rep1, "Send the reference list", now.Add(24*time.Hour))
	mail.ask(both, "Could you send me the quote? Thanks.", sent)

	colleagues := e.SeedDeal(t, "Colleague's deal", pipeline, open, &e.Rep2)
	ownerTask(t, e, colleagues, e.Rep1, "Review the colleague's offer", now.Add(3*time.Hour))

	called := e.SeedDeal(t, "Called by a colleague", pipeline, open, &e.Rep1)
	callAt := now.Add(-20 * time.Minute)
	subject := "Call with the buyer"
	if _, _, err := e.Activities.LogActivity(e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms), activities.LogActivityInput{
		Kind: "call", Subject: &subject, OccurredAt: &callAt, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "deal", EntityID: called}},
	}); err != nil {
		t.Fatal(err)
	}

	mail.classify(now)
	x.recompute(t, []ids.UUID{both, called})
	perms := maps.Clone(x.perms.Objects)
	_ = perms
	out := homeDealsAt(t, e, x.perms, now)
	rows := homeRowsOf(out)

	t.Run("an unanswered request and a distinct future task both survive", func(t *testing.T) {
		if _, ok := rows[both]; !ok {
			t.Fatal("the deal has no row")
		}
		n := 0
		for _, r := range out.Deals {
			if ids.UUID(r.Id) == both {
				n++
			}
		}
		if n != 1 {
			t.Errorf("the deal has %d rows, want 1", n)
		}
		if !slices.ContainsFunc(out.OtherWork, func(item briefapi.WorklistItem) bool {
			return subjectIs(item, both) && item.Source == briefapi.WorklistItemSourceTask
		}) {
			t.Fatal("the separate reference list task was lost behind the unanswered quote request")
		}
		if got := rows[both].State; got != commonapi.HomeDealRowStateActNow {
			t.Errorf("the deal is %s, want act_now for the unanswered request", got)
		}
	})

	t.Run("a task of the reader on a colleague's deal is other work and the deal is not a row", func(t *testing.T) {
		if _, ok := rows[colleagues]; ok {
			t.Error("a colleague's deal is a row of the reader")
		}
		found := false
		for _, item := range out.OtherWork {
			found = found || subjectIs(item, colleagues)
		}
		if !found {
			t.Error("the reader's task on the colleague's deal is not in Other work")
		}
	})

	t.Run("a colleague who called twenty minutes ago is named with the time", func(t *testing.T) {
		row := rows[called]
		if row.Colleague == nil || row.Colleague.LastContact == nil {
			t.Fatalf("no colleague contact on the row: %+v", row.Colleague)
		}
		last := row.Colleague.LastContact
		if ids.UUID(last.By.Id) != e.Rep2 || last.Kind != "call" || !last.At.Equal(callAt) {
			t.Errorf("last contact %+v, want a call by Rep2 at %s", last, callAt)
		}
	})
}

func TestHomeDealsNamesWhoHoldsAMailTheReaderMayNotOpen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep2)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	company := e.SeedCompany(t, "Account of the reader", &e.Rep1)
	deal := e.SeedDeal(t, "Closed mail", pipeline, open, &e.Rep2)
	e.WsExec(t, `UPDATE deal SET company_id = $1 WHERE id = $2`, company, deal)
	message := mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	x.recompute(t, []ids.UUID{deal})
	e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, message)

	row := homeRowsOf(homeDealsAt(t, e, x.perms, now))[deal]
	if row.Colleague == nil || row.Colleague.Holder == nil {
		t.Fatalf("the row names no holder: %+v", row.Colleague)
	}
	if ids.UUID(row.Colleague.Holder.By.Id) != e.Rep2 || !row.Colleague.Holder.At.Equal(sent) {
		t.Errorf("the holder is %+v at %s, want Rep2 at %s", row.Colleague.Holder.By, row.Colleague.Holder.At, sent)
	}
	if row.Source.Ref != nil {
		t.Errorf("the row cites a mail the reader may not open: %+v", row.Source.Ref)
	}

	// Rep3 was only copied in. The deal owner still holds the mail.
	e.WsExec(t, `INSERT INTO activity_participant (activity_id, user_id, role, address) VALUES ($1, $2, 'cc', 'copied@own.test')`, message, e.Rep3)
	row = homeRowsOf(homeDealsAt(t, e, x.perms, now))[deal]
	if row.Colleague == nil || row.Colleague.Holder == nil || ids.UUID(row.Colleague.Holder.By.Id) != e.Rep2 {
		t.Errorf("with a colleague in copy the row names %+v, want the deal owner", row.Colleague)
	}

	// The standing is not recomputed yet, and the mail is already gone.
	for label, change := range map[string]string{
		"archived":         `UPDATE activity SET archived_at = now() WHERE id = $1`,
		"taken off a deal": `WITH back AS (UPDATE activity SET archived_at = NULL WHERE id = $1) DELETE FROM activity_link WHERE activity_id = $1 AND deal_id IS NOT NULL`,
	} {
		e.WsExec(t, change, message)
		if row := homeRowsOf(homeDealsAt(t, e, x.perms, now))[deal]; row.Colleague != nil && row.Colleague.Holder != nil {
			t.Errorf("%s: the row still says %+v holds the mail", label, row.Colleague.Holder.By)
		}
	}
}

func TestHomeDealsOrdersTwentyActNowAndThreeHundredWaiting(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)

	var all, asked []ids.UUID
	for i := range 20 {
		id := e.SeedDeal(t, fmt.Sprintf("Asked %02d", i), pipeline, open, &e.Rep1)
		mail.ask(id, "Could you send me the quote? Thanks.", sent.Add(time.Duration(i)*time.Minute))
		asked, all = append(asked, id), append(all, id)
	}
	for i := range 300 {
		all = append(all, e.SeedDeal(t, fmt.Sprintf("Waiting %03d", i), pipeline, open, &e.Rep1))
	}
	mail.classify(now)
	x.recompute(t, all)

	out := homeDealsAt(t, e, x.perms, now)
	if len(out.Deals) != 320 || out.Header.OpenDeals != 320 {
		t.Fatalf("%d rows and header %d, want 320 of both", len(out.Deals), out.Header.OpenDeals)
	}
	if got := out.Counts.ByState.ActNow; got != 20 {
		t.Errorf("act now counts %d, want 20", got)
	}
	if got := out.Counts.ByState.Waiting; got != 300 {
		t.Errorf("waiting counts %d, want 300", got)
	}
	for i, row := range out.Deals {
		wantAct := i < 20
		if (row.State == commonapi.HomeDealRowStateActNow) != wantAct {
			t.Fatalf("row %d is %s: the 20 Act now rows must come first", i, row.State)
		}
		if row.Rank != i {
			t.Fatalf("row %d has rank %d", i, row.Rank)
		}
	}
	_ = asked
}

func TestHomeDealsKeepsEveryDealRowWhenALaneFails(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	a := e.SeedDeal(t, "One", pipeline, open, &e.Rep1)
	b := e.SeedDeal(t, "Two", pipeline, open, &e.Rep1)
	if _, err := integration.OwnerConn(t).Exec(context.Background(), `ALTER TABLE booking_page RENAME TO booking_page_broken`); err != nil {
		t.Fatal(err)
	}

	out := homeDealsAt(t, e, integration.AccountRepPerms, clocktest.Now(t))
	rows := homeRowsOf(out)
	if _, ok := rows[a]; !ok {
		t.Error("deal one is missing")
	}
	if _, ok := rows[b]; !ok {
		t.Error("deal two is missing")
	}
	if out.Sections.Deals.State != briefapi.HomeSectionStateStateLoaded {
		t.Errorf("the Deals section is %s, want loaded", out.Sections.Deals.State)
	}
	if out.Sections.OtherWork.State == briefapi.HomeSectionStateStateLoaded {
		t.Error("Other work says loaded though a lane failed")
	}
	if out.Sections.OtherWork.FailedSources == nil || !slices.Contains(*out.Sections.OtherWork.FailedSources, "booking_health") {
		t.Errorf("other work names %v, want booking_health as the failed source", out.Sections.OtherWork.FailedSources)
	}
	if out.System.State.State != briefapi.HomeSectionStateStatePartial ||
		out.System.State.FailedSources == nil || !slices.Contains(*out.System.State.FailedSources, "booking_health") {
		t.Errorf("the System tab says %+v, want partial with booking_health failed", out.System.State)
	}
}

// With no saved review a row shows the chance the deal's own page shows. That
// includes a probability a colleague set. A failed read costs only the chance.
func TestHomeShowsTheDealPagesWinChanceWithoutAReview(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	staged := e.SeedDeal(t, "Follows its stage", pipeline, open, &e.Rep1)
	typed := e.SeedDeal(t, "Set by a colleague", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET win_probability_override = 70, win_probability_set_by = 'human' WHERE id = $1`, typed)

	rows := homeRowsOf(homeDealsAt(t, e, integration.AccountRepPerms, clocktest.Now(t)))
	store := deals.NewStore(e.DB(), compose.DealsInstallation())
	reader := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AccountRepPerms)
	for id, source := range map[ids.UUID]commonapi.HomeDealRowWinProbabilitySource{
		staged: commonapi.HomeDealRowWinProbabilitySourceStage, typed: commonapi.HomeDealRowWinProbabilitySourceHuman,
	} {
		page, err := store.GetDeal(reader, ids.From[ids.DealKind](id), storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		row := rows[id]
		if row.WinProbability == nil || row.WinProbabilitySource == nil || row.WinChance == nil {
			t.Fatalf("%s: the row lacks its chance: %+v", row.Name, row)
		}
		if *row.WinProbability != *page.WinProbability || !reflect.DeepEqual(row.WinChance, page.WinChance) || *row.WinProbabilitySource != source {
			t.Errorf("%s: Home shows %d%% from %s (%+v), the deal page %d%% (%+v)", row.Name,
				*row.WinProbability, *row.WinProbabilitySource, row.WinChance, *page.WinProbability, page.WinChance)
		}
	}

	if _, err := integration.OwnerConn(t).Exec(context.Background(), `ALTER TABLE forecast_contribution RENAME TO forecast_contribution_broken`); err != nil {
		t.Fatal(err)
	}
	broken := homeDealsAt(t, e, integration.AccountRepPerms, clocktest.Now(t))
	if len(broken.Deals) != 2 || broken.Deals[0].WinProbability != nil || broken.Deals[1].WinProbability != nil {
		t.Errorf("with the chance unreadable Home lists %+v, want both deals without a chance", broken.Deals)
	}
	if failed := broken.Sections.Deals.FailedSources; failed == nil || !slices.Contains(*failed, "win_chances") {
		t.Errorf("the Deals section names %v, want win_chances as the failed source", failed)
	}
}

func TestHomeDistinguishesTheTaskAssigneeFromTheAccountOwner(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	x := newStoredEnv(t, e, now)
	company := e.SeedCompany(t, "Shared account", &e.Rep1)
	deal := e.SeedDeal(t, "Delivery", pipeline, open, &e.Rep2)
	e.WsExec(t, `UPDATE deal SET company_id=$1 WHERE id=$2`, company, deal)
	ownerTask(t, e, deal, e.Rep2, "Check delivery dates", now.Add(-24*time.Hour))
	x.recompute(t, []ids.UUID{deal})
	read := func() commonapi.HomeDealRow { return homeRowsOf(homeDealsAt(t, e, x.perms, now))[deal] }
	row := read()
	if row.CountsForToday || row.Action != nil || row.Source.TaskTitle == nil || *row.Source.TaskTitle != "Check delivery dates" || row.Source.Ref == nil {
		t.Fatalf("account row lost the task or assigned it to the reader: %+v", row)
	}
	if row.Source.TaskAssignee == nil || row.Colleague == nil || row.Colleague.Answering == nil || *row.Source.TaskAssignee != row.Colleague.Answering.Name || *row.Source.TaskAssignee == "" {
		t.Fatalf("task and owner names: %+v / %+v", row.Source, row.Colleague)
	}
	e.WsExec(t, `UPDATE activity SET audience='participants',captured_by=$1 WHERE id=$2`, "human:"+e.Rep2.String(), row.Source.Ref.Id)
	hidden := read()
	if hidden.Source.TaskTitle != nil || hidden.Source.TaskAssignee != nil || hidden.Source.Ref != nil || strings.Contains(hidden.Sentence.Text, "Check delivery dates") {
		t.Errorf("a hidden task reached Home: %+v", hidden.Source)
	}
}

func TestHomePromotesBothBuyerRequestsOnOneDeal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	at := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	deal := e.SeedDeal(t, "Expansion", pipeline, open, &e.Rep1)
	quote := mail.ask(deal, "Can you send the revised quote by 12:00?", at)
	references := mail.ask(deal, "Please send two reference customers by 15:00.", at.Add(time.Minute))
	now := at.Add(2 * time.Hour)
	stored := newStoredEnv(t, e, now)
	check := func(stage string) {
		t.Helper()
		home := homeDealsAt(t, e, stored.perms, now)
		row := homeRowsOf(home)[deal]
		if home.Counts.WorkThrough != 2 {
			t.Errorf("%s: want two buyer replies, got counts %+v and %d other rows", stage, home.Counts, len(home.OtherWork))
		}
		sources := map[string]string{}
		for _, item := range home.OtherWork {
			if item.Source == briefapi.WorklistItemSourceTask && item.SourceRecord != nil {
				sources["activity:"+item.Id] = "mail:" + item.SourceRecord.Id.String()
			}
		}
		if home.PriorityOrder == nil {
			t.Fatalf("missing priorities or source for the deal: %+v", row.Source)
		}
		seen := map[string]int{}
		for _, priority := range *home.PriorityOrder {
			key := priority.Obligation
			if key == "deal:"+deal.String() && row.Source.Ref != nil {
				key = "mail:" + row.Source.Ref.Id.String()
			}
			if source, ok := sources[key]; ok {
				key = source
			}
			seen[key]++
		}
		for _, id := range []ids.UUID{quote, references} {
			if seen["mail:"+id.String()] != 1 {
				t.Errorf("%s: want one priority for request %s, got %v", stage, id, seen)
			}
		}
	}
	check("confirmed")
	mail.classify(now)
	check("classified")
	stored.recompute(t, []ids.UUID{deal})
	check("stored")
}
