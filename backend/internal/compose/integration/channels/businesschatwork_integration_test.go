// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	replyAccount  = "71020"
	replyCustomer = "491701240001"
)

var replyReaderPerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"activity":              {Read: true, Update: true},
		"contact":               {Read: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

type replyWorkEnv struct {
	e          *integration.Env
	now        time.Time
	rep1, rep2 context.Context
}

func newReplyWorkEnv(t *testing.T) replyWorkEnv {
	t.Helper()
	e := integration.Setup(t)
	return replyWorkEnv{
		e: e, now: clocktest.Now(t).Truncate(time.Second),
		rep1: integration.OnSeat(e.As(e.Rep1, []ids.UUID{e.Team1}, replyReaderPerms), principal.SeatFull),
		rep2: integration.OnSeat(e.As(e.Rep2, []ids.UUID{e.Team1}, replyReaderPerms), principal.SeatFull),
	}
}

func (r replyWorkEnv) worklist(ctx context.Context, t *testing.T) briefapi.Worklist {
	t.Helper()
	svc := compose.NewAttentionService(r.e.Pool, approvals.NewService(r.e.DB()), func() time.Time { return r.now })
	page, err := svc.Worklist(ctx, "mine", "all", ids.Nil, 100, "")
	if err != nil {
		t.Fatalf("read Worklist: %v", err)
	}
	return page
}

func TestBusinessChatWorkStaysSharedThroughItsLifecycle(t *testing.T) {
	t.Parallel()
	cases := []struct {
		provider, decision string
	}{
		{"telegram_business", "merge"},
		{"telegram_business", "keep separate"},
		{"whatsapp", "merge"},
		{"whatsapp", "keep separate"},
		{"zalo_oa", "merge"},
		{"zalo_oa", "keep separate"},
	}
	for _, tc := range cases {
		t.Run(tc.provider+"/"+tc.decision, func(t *testing.T) {
			provider := tc.provider
			r := newReplyWorkEnv(t)
			existing := r.e.SeedContact(t, "Demo Customer", &r.e.Rep2)
			link := replyWorkConnection(t, r, provider)
			sink := compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{})
			second := r.now.Add(-time.Minute)
			first := second.Add(-time.Minute)
			file := func(n int, at time.Time, outbound bool) {
				t.Helper()
				fileReplyWorkMessage(t, r, sink, provider, link, n, at, outbound)
			}

			file(1, first, false)
			row := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue)
			if row == nil || !slices.Contains(row.Actions, briefapi.WorklistItemActionsTake) || row.Version == nil || row.BusinessReply.Preview == nil || *row.BusinessReply.Preview != "message 1" {
				t.Fatalf("first message did not open takeable work: %+v", row)
			}
			if other := onlyBusinessReply(t, r.worklist(r.rep2, t).Queue); other == nil || other.Id != row.Id {
				t.Fatalf("teammate received different work: %+v", other)
			}
			outside := integration.OnSeat(r.e.As(r.e.Rep3, []ids.UUID{r.e.Team2}, replyReaderPerms), principal.SeatFull)
			if got := onlyBusinessReply(t, r.worklist(outside, t).Queue); got != nil {
				t.Fatalf("a non-reader saw work: %+v", got)
			}
			proveBusinessReplyAtHome(outside, t, r, row.Id)
			taskID := ids.From[ids.ActivityKind](ids.MustParse(row.Id))
			claimedBy := takeBusinessReplyConcurrently(t, r, taskID, *row.Version)
			survivor := reviewBusinessReplyContact(t, r, row, existing, tc.decision == "merge")

			file(2, second, false)
			file(2, second, false)
			file(3, first.Add(time.Second), true)
			got := onlyBusinessReply(t, r.worklist(r.rep2, t).Queue)
			if got == nil || got.Id != row.Id || got.Owner == nil || got.Owner.Id == nil || ids.UUID(*got.Owner.Id) != claimedBy ||
				got.BusinessReply.Preview == nil || *got.BusinessReply.Preview != "message 2" {
				t.Fatalf("shared work did not keep the claimant and newest inbound message: %+v", got)
			}
			if got.Subject == nil || ids.UUID(got.Subject.Id) != survivor {
				t.Fatalf("the reviewed conversation is filed on the wrong contact: %+v", got.Subject)
			}
			file(4, second, true)
			if got := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue); got != nil {
				t.Fatalf("native reply left work open: %+v", got)
			}
			file(5, second, false)
			got = onlyBusinessReply(t, r.worklist(r.rep2, t).Queue)
			if got == nil || got.Id == row.Id || (got.Owner != nil && got.Owner.Id != nil) {
				t.Fatalf("fresh message did not open fresh work: %+v", got)
			}
			completedAt := proveBusinessReplyHandover(outside, t, r, link, got)
			file(6, completedAt.Truncate(time.Second).Add(time.Second), false)
			if got := onlyBusinessReply(t, r.worklist(outside, t).Queue); got == nil {
				t.Fatal("a new message after explicit completion did not open work")
			}
			for _, ending := range accountEndings {
				if ending.provider == provider {
					ending.end(t, r, link)
					break
				}
			}
			requireNoOpenReplyWork(t, r, link)
			if got := onlyBusinessReply(t, r.worklist(outside, t).Queue); got != nil {
				t.Fatalf("disconnected account still has work: %+v", got)
			}
		})
	}
}

func proveBusinessReplyAtHome(outside context.Context, t *testing.T, r replyWorkEnv, task string) {
	t.Helper()
	svc := compose.NewAttentionService(r.e.Pool, approvals.NewService(r.e.DB()), func() time.Time { return r.now }).ShapedForHome()
	for i, ctx := range []context.Context{r.rep1, r.rep2, outside} {
		page, err := svc.WorklistView(ctx, "today", "mine", "all", ids.Nil, 100, "")
		if err != nil {
			t.Fatalf("read Home's work: %v", err)
		}
		if page.Focus == nil {
			t.Fatal("Home omitted Focus")
		}
		got := onlyBusinessReply(t, page.Focus.Items)
		if i == 2 && got != nil || i != 2 && (got == nil || got.Id != task) {
			t.Fatalf("Home showed the wrong reply task: %+v", got)
		}
	}
}

func proveBusinessReplyHandover(outside context.Context, t *testing.T, r replyWorkEnv, link ids.UUID, row *briefapi.WorklistItem) time.Time {
	t.Helper()
	taskID := ids.From[ids.ActivityKind](ids.MustParse(row.Id))
	if _, err := r.e.Activities.TakeTask(r.rep1, taskID, *row.Version); err != nil {
		t.Fatalf("take work before handover: %v", err)
	}
	r.e.WsExec(t, `UPDATE capture_connection SET reader_team_id = @team
		WHERE id = (SELECT seat_id FROM channel_connection WHERE id = @link)`, pgx.StrictNamedArgs{"team": r.e.Team2, "link": link})
	if got := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue); got != nil {
		t.Fatalf("former reader retained work: %+v", got)
	}
	after := onlyBusinessReply(t, r.worklist(outside, t).Queue)
	if after == nil || after.Id != row.Id || !slices.Contains(after.Actions, briefapi.WorklistItemActionsTake) || (after.Owner != nil && after.Owner.Id != nil) {
		t.Fatalf("next reader could not reclaim the task: %+v", after)
	}
	if _, err := r.e.Activities.UpdateActivity(outside, taskID, activities.UpdateActivityInput{
		Subject: new("different task"), IfVersion: after.Version,
	}); err == nil {
		t.Fatal("a team member edited the shared task subject")
	}
	taken, err := r.e.Activities.TakeTask(outside, taskID, *after.Version)
	if err != nil || taken.AssigneeId == nil || ids.UUID(*taken.AssigneeId) != r.e.Rep3 {
		t.Fatalf("claim the handed-over task: %+v (%v)", taken.AssigneeId, err)
	}
	completed, err := r.e.Activities.UpdateActivity(outside, taskID, activities.UpdateActivityInput{IsDone: new(true), IfVersion: taken.Version})
	if err != nil || completed.DoneAt == nil {
		t.Fatalf("explicitly complete the reply task: %v", err)
	}
	if got := onlyBusinessReply(t, r.worklist(outside, t).Queue); got != nil {
		t.Fatalf("explicit completion left work open: %+v", got)
	}
	return *completed.DoneAt
}

func takeBusinessReplyConcurrently(t *testing.T, r replyWorkEnv, task ids.ActivityID, version int64) ids.UUID {
	t.Helper()
	var take sync.WaitGroup
	var claimed [2]ids.UUID
	for i, who := range []context.Context{r.rep1, r.rep2} {
		take.Go(func() {
			result, err := r.e.Activities.TakeTask(who, task, version)
			if err == nil && result.AssigneeId != nil {
				claimed[i] = ids.UUID(*result.AssigneeId)
			}
		})
	}
	take.Wait()
	switch {
	case claimed[0].IsZero() && !claimed[1].IsZero():
		return claimed[1]
	case !claimed[0].IsZero() && claimed[1].IsZero():
		return claimed[0]
	default:
		t.Fatalf("wanted one claimant, got %v", claimed)
		return ids.Nil
	}
}

func reviewBusinessReplyContact(t *testing.T, r replyWorkEnv, row *briefapi.WorklistItem, existing ids.UUID, accept bool) ids.UUID {
	t.Helper()
	if row.Subject == nil || ids.UUID(row.Subject.Id) == existing {
		t.Fatalf("name alone routed a customer to an existing contact: %+v", row.Subject)
	}
	sender := ids.UUID(row.Subject.Id)
	store := r.e.Contacts
	ctx := r.e.Admin()
	current, err := store.GetContact(r.rep1, ids.From[ids.ContactKind](sender), storekit.LiveOnly)
	if err != nil || current.ChannelIdentities == nil || len(*current.ChannelIdentities) != 1 ||
		(*current.ChannelIdentities)[0].CustomerId != replyCustomer || current.LastActivityAt == nil {
		t.Fatalf("customer identity or activity is missing: %+v (%v)", current, err)
	}
	pairs, _, err := store.ListDedupeCandidates(ctx, contacts.DedupeQueueInput{EntityType: "contact"})
	if err != nil || len(pairs) != 1 {
		t.Fatalf("expected one reviewable pair: %+v (%v)", pairs, err)
	}
	disposition, winner := "not_a_duplicate", (*ids.UUID)(nil)
	if accept {
		disposition, winner = "merge", &existing
		sender = existing
	}
	if _, err := store.DisposeDedupeCandidate(ctx, pairs[0].ID, disposition, winner); err != nil {
		t.Fatalf("decide the same-name pair: %v", err)
	}
	return sender
}

func onlyBusinessReply(t *testing.T, rows []briefapi.WorklistItem) *briefapi.WorklistItem {
	t.Helper()
	var found *briefapi.WorklistItem
	for i := range rows {
		if rows[i].BusinessReply != nil {
			if found != nil {
				t.Fatal("multiple open reply tasks")
			}
			found = &rows[i]
		}
	}
	return found
}

func replyWorkConnection(t *testing.T, r replyWorkEnv, provider string) ids.UUID {
	t.Helper()
	ctx := r.e.Admin()
	link := ids.NewV7()
	if err := database.WithTx(ctx, r.e.Pool, func(tx pgx.Tx) error {
		seat, err := capture.EnsureChatSeatTx(ctx, tx, capture.ChatSeat{
			Provider: provider, Account: replyAccount, ReaderTeam: r.e.Team1, By: r.e.AdminUser,
		})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO channel_connection
			(id, provider, channel_id, channel_label, credential_ref, status, connected_by, account_id, ownership, approved_at, seat_id)
			VALUES (@link, @provider, @account, 'Demo account', '', 'connected', @admin, @account, 'workspace', now(), @seat)`,
			pgx.StrictNamedArgs{"link": link, "provider": provider, "account": replyAccount, "admin": r.e.AdminUser, "seat": seat})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return link
}

func fileReplyWorkMessage(t *testing.T, r replyWorkEnv, sink *capture.Sink, provider string, id ids.UUID, n int, at time.Time, outbound bool) {
	t.Helper()
	ctx := sinkConnectorCtx(r.e)
	if provider != "telegram_business" {
		actor, _ := principal.Actor(ctx)
		actor.ID = "connector:" + provider
		ctx = principal.WithActor(ctx, actor)
	}
	live, err := capture.FileThroughLiveChatLink(ctx, r.e.Pool, id.String(), ids.Nil, func(_ pgx.Tx, link capture.LiveChatLink) error {
		binding, msg, err := mappedReplyWorkMessage(provider, link.ChatLink, n, at, outbound)
		if err != nil {
			return err
		}
		_, err = capture.FileChatMessage(ctx, sink, binding, msg)
		return err
	})
	if err != nil || !live {
		t.Fatalf("file %s message %d through live link: %v (live %t)", provider, n, err, live)
	}
}

// A discarded original on a live link is destroyed and counts as processed. A
// paused or stale link files nothing: the original goes and no success is kept.
func TestADiscardedOriginalCountsAsProcessed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		before    string
		processed bool
	}{
		"live":   {"", true},
		"paused": {`UPDATE channel_connection SET capture_enabled = false WHERE id = $1`, false},
		"stale":  {`UPDATE channel_connection SET capture_resumed_at = now() WHERE id = $1`, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReplyWorkEnv(t)
			link := replyWorkConnection(t, r, "telegram_business")
			var raw ids.UUID
			if err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
				var err error
				raw, err = capture.InsertRawCaptureTx(r.e.Admin(), tx, capture.RawRecord{
					SourceSystem: "telegram", SourceID: "discard-" + name, Payload: []byte(`{}`),
				})
				if err != nil || tc.before == "" {
					return err
				}
				_, err = tx.Exec(r.e.Admin(), tc.before, link)
				return err
			}); err != nil {
				t.Fatal(err)
			}

			live, err := capture.FileThroughLiveChatLink(sinkConnectorCtx(r.e), r.e.Pool, link.String(), raw, func(pgx.Tx, capture.LiveChatLink) error {
				return capture.ErrDiscardOriginal
			})
			if err != nil || live != tc.processed {
				t.Fatalf("discarding: %v (live %t), want live %t", err, live, tc.processed)
			}
			var kept bool
			var processed *time.Time
			if err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(r.e.Admin(), `SELECT EXISTS (SELECT 1 FROM raw_capture WHERE id = $2),
					(SELECT s.last_success_at FROM capture_sync_state s
					   JOIN channel_connection c ON c.seat_id = s.connection_id WHERE c.id = $1)`, link, raw).Scan(&kept, &processed)
			}); err != nil {
				t.Fatal(err)
			}
			if kept {
				t.Error("the discarded original is still stored")
			}
			if (processed != nil) != tc.processed {
				t.Errorf("last_success_at %v, want it set = %t", processed, tc.processed)
			}
		})
	}
}

// A copy waiting for its reply's send, or one that lost a race to another
// copy, is tried again without marking the account failing. Any other filing
// error still marks it. Every ingest worker records its result the same way.
func TestAFilingThatWaitsForAnotherWriterLeavesTheAccountHealthy(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cause   error
		failing bool
	}{
		"reply in flight": {capture.ErrBusinessReplyInFlight, false},
		"lost the race":   {capture.ErrBusinessReplyCopyRaced, false},
		"other conflict":  {apperrors.ErrConflict, true},
		"other failure":   {errors.New("the sink refused the message"), true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReplyWorkEnv(t)
			link := replyWorkConnection(t, r, "telegram_business")
			_, err := capture.FileThroughLiveChatLink(sinkConnectorCtx(r.e), r.e.Pool, link.String(), ids.Nil, func(pgx.Tx, capture.LiveChatLink) error {
				return tc.cause
			})
			if !errors.Is(err, tc.cause) {
				t.Fatalf("filing returned %v, want the cause %v", err, tc.cause)
			}
			var failing bool
			if err := database.WithTx(r.e.Admin(), r.e.Pool, func(tx pgx.Tx) error {
				return tx.QueryRow(r.e.Admin(), `SELECT EXISTS (SELECT 1 FROM capture_sync_state s
					JOIN channel_connection c ON c.seat_id = s.connection_id
					WHERE c.id = $1 AND s.failing_since IS NOT NULL)`, link).Scan(&failing)
			}); err != nil {
				t.Fatal(err)
			}
			if failing != tc.failing {
				t.Errorf("the account reads failing = %t, want %t", failing, tc.failing)
			}
		})
	}
}

func mappedReplyWorkMessage(provider string, link connector.ChatLink, n int, at time.Time, outbound bool) (connector.ChatBinding, connector.ChatMessage, error) {
	text := fmt.Sprintf("message %d", n)
	switch provider {
	case whatsapp.Provider:
		msg := whatsapp.Message{
			WABAID: "demo-waba", PhoneNumberID: replyAccount, ID: fmt.Sprintf("wamid.demo%d", n),
			Direction: whatsapp.Inbound, CounterpartyPhone: replyCustomer,
			DisplayName: "Demo Customer", Kind: whatsapp.KindText, Text: text, At: at,
		}
		if n >= 2 {
			msg.CounterpartyUserID = "demo-business-scoped-id"
		}
		if n >= 3 {
			msg.CounterpartyPhone = ""
		}
		if outbound {
			msg.Direction = whatsapp.Outbound
		}
		chat, err := whatsapp.ChatMessage(msg)
		return whatsapp.ChatBinding(msg, link), chat, err
	case zalo.Provider:
		event, sender, recipient := "user_send_text", replyCustomer, replyAccount
		if outbound {
			event, sender, recipient = "oa_send_text", replyAccount, replyCustomer
		}
		ev, err := zalo.Decode(fmt.Appendf(nil, `{"event_name":%q,"timestamp":%q,"sender":{"id":%q,"display_name":"Demo Customer"},"recipient":{"id":%q,"display_name":"Demo Customer"},"message":{"msg_id":%q,"text":%q}}`,
			event, strconv.FormatInt(at.UnixMilli(), 10), sender, recipient, strconv.Itoa(n), text))
		if err != nil {
			return connector.ChatBinding{}, connector.ChatMessage{}, err
		}
		chat, err := zalo.ChatMessage(ev)
		return zalo.ChatBinding(ev, link), chat, err
	default:
		sender := replyCustomer
		if outbound {
			sender = replyAccount
		}
		raw, err := telegram.BuildRawEnvelope("42", fmt.Appendf(nil, `{"update_id":%d,"business_message":{"business_connection_id":"demo","message_id":%d,"from":{"id":%s,"first_name":"Demo","last_name":"Customer"},"chat":{"id":%s,"type":"private","first_name":"Demo","last_name":"Customer"},"date":%d,"text":%q}}`,
			n, n, sender, replyCustomer, at.Unix(), text))
		if err != nil {
			return connector.ChatBinding{}, connector.ChatMessage{}, err
		}
		return telegram.ParseChatMessage(raw, &link)
	}
}

func TestReplayingAChatReplyRespectsUndo(t *testing.T) {
	t.Parallel()
	r, task := claimedReplyTask(t)
	link := ids.MustParse(r.e.WsScalar(t, `SELECT business_chat_link_id::text FROM activity WHERE id=$1`, task))
	sink := compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{})
	fileReplyWorkMessage(t, r, sink, "whatsapp", link, 2, r.now, true)
	if got := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue); got != nil {
		t.Fatal("native reply did not close the task")
	}
	version := replyTaskVersion(t, r, task)
	if _, err := r.e.Activities.UpdateActivity(r.rep1, ids.From[ids.ActivityKind](task), activities.UpdateActivityInput{IsDone: new(false), IfVersion: &version}); err != nil {
		t.Fatal(err)
	}
	outbound := ids.MustParse(r.e.WsScalar(t, `SELECT id::text FROM activity WHERE business_chat_link_id=$1 AND direction='outbound'`, link))
	if err := r.e.Activities.SettleBusinessChat(r.rep1, link, outbound); err != nil {
		t.Fatal(err)
	}

	if got := onlyBusinessReply(t, r.worklist(r.rep1, t).Queue); got == nil || got.Id != task.String() {
		t.Fatalf("replayed reply overwrote a reader's Undo: %+v", got)
	}
}

func TestAChatTaskIsNotAnEmailToTheSameCustomer(t *testing.T) {
	t.Parallel()
	r, task := claimedReplyTask(t)
	contact := ids.MustParse(r.e.WsScalar(t, `SELECT contact_id::text FROM activity_link WHERE activity_id=$1 AND contact_id IS NOT NULL`, task))
	const address = "buyer@inquiries.test"
	if _, err := r.e.Contacts.UpdateContact(r.e.Admin(), ids.From[ids.ContactKind](contact), contacts.UpdateContactInput{
		Emails: []contacts.ContactEmailInput{{Email: address, EmailType: "work", IsPrimary: true}},
	}); err != nil {
		t.Fatal(err)
	}
	rep := r.e.As(r.e.Rep1, nil, integration.AdminPerms)
	sent, _, err := r.e.Activities.LogActivity(rep, activities.LogActivityInput{
		Kind: "email", Subject: new("Receipt"), Source: "manual", Direction: new("outbound"), OccurredAt: new(r.now.Add(time.Hour)),
		EmailFrom: "sender@inquiries.test", EmailTo: []string{address}, CounterpartyOutboundAttested: true,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := r.e.Activities.GetActivity(rep, ids.From[ids.ActivityKind](task), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if row.ContentState == nil || *row.ContentState != commonapi.ActivityContentStateAvailable {
		t.Fatal("the claimant cannot read the chat task")
	}
	if err := database.WithTx(rep, r.e.Pool, func(tx pgx.Tx) error {
		page := []commonapi.Activity{row}
		if err := activities.WithOffersEmail(rep, tx, page); err != nil {
			return err
		}
		if page[0].OffersEmail {
			t.Error("a business chat task offered an email instead of its account reply")
		}
		n, err := r.e.Activities.CompleteContactTasksAnsweredByTx(principal.SystemActing(rep, "system:test"), tx, ids.From[ids.ActivityKind](ids.UUID(sent.Id)))
		if n != 0 {
			t.Errorf("mail to a chat customer closed %d tasks, want none", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
