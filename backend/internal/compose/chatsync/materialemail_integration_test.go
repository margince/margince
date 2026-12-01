// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package chatsync

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/chatlinks/slack"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	routineAsk  = "Hi Alex, can we move our check-in to Friday afternoon instead?"
	routineAck  = "Friday afternoon works for me, thanks.\n\nBest,\nAlex Rep\n--\nAlex Rep | Account Executive | Gradion"
	deadlineAsk = "Thanks for the draft. We need the proposal deadline moved from 1 March to 14 March, because our legal review will not finish earlier. Friday afternoon is fine for the check-in.\n\nBest,\nCarla Customer\n--\nCarla Customer\nCEO, Acme Corp\n\nOn Mon, 2 Feb 2026, Alex Rep wrote:\n> We offer a 10% discount if you sign by 1 March.\n> Please confirm the Monday slot."
)

// materialModel is the model boundary of the semantic step. It reads only the
// email text a request carries, as the real model would.
type materialModel struct {
	mu       sync.Mutex
	requests []model.Request
	fail     error
}

func (m *materialModel) Complete(_ context.Context, request model.Request) (model.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, request)
	if m.fail != nil {
		return model.Response{}, m.fail
	}
	content := request.Messages[0].Content
	if strings.Contains(content, "proposal deadline") {
		return model.Response{Text: `{"relevant":true,"reason":"deadline change","title":"Deadline moved","summary":"The customer asks to move the proposal deadline from 1 March to 14 March; legal review is the reason and no one has accepted yet.","decisions":[],"open_questions":[]}`}, nil
	}
	return model.Response{Text: `{"relevant":false,"reason":"logistics","title":"","summary":"","decisions":[],"open_questions":[]}`}, nil
}

func (m *materialModel) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.requests)
}

type anyProviderSessions struct{ session chatlinks.Session }

func (anyProviderSessions) Open(context.Context) (chatlinks.Session, error) {
	return chatlinks.Session{}, chatlinks.ErrBotNotConnected
}

func (n anyProviderSessions) OpenProvider(context.Context, string) (chatlinks.Session, error) {
	return n.session, nil
}

// materialRig is a deal channel on the native outbound engine with a Slack
// HTTP boundary. The provider name only selects the engine's provider-specific
// formatting; the decision under test is the engine's.
type materialRig struct {
	e          *flushEnv
	server     *httptest.Server
	dispact    *dispacttest.Server
	lane       *materialModel
	mu         sync.Mutex
	posts      []string
	updates    int
	widened    bool
	connection ids.UUID
}

func newMaterialRig(t *testing.T, provider, verbosity string) *materialRig {
	t.Helper()
	r := &materialRig{e: setupFlush(t), lane: &materialModel{}}
	e := r.e
	e.seedRoles(t, map[ids.UUID]string{e.rep: "admin"})
	e.exec(t, `UPDATE app_user SET seat_type='full' WHERE id=$1`, e.rep)
	if err := e.owner.QueryRow(context.Background(), `SELECT connection_id FROM chat_link WHERE id=$1`, e.link).Scan(&r.connection); err != nil {
		t.Fatal(err)
	}
	address := ""
	if provider == "dispact" {
		address = "https://chat.test"
	}
	e.exec(t, `UPDATE channel_connection SET provider=$2,channel_id='T_NATIVE',address=NULLIF($3,'') WHERE id=$1`, r.connection, provider, address)
	slug := "C_NATIVE"
	if provider == "dispact" {
		slug = dispacttest.ChannelID("acme")
	}
	e.exec(t, `UPDATE chat_link SET provider=$2,channel_slug=$4,message_detail='brief',verbosity=$3,native_identity=($2='dispact') WHERE id=$1`, e.link, provider, verbosity, slug)
	var chat chatlinks.Chat
	if provider == "dispact" {
		e.chat.Native(dispacttest.Member{ID: "U_REP", Name: "Rita Rep", Email: "rep@chat.test", Token: "pat_rep"})
		r.dispact = e.chat
		chat = dispact.NewCanonical(e.flusher.Chats.(httpChats).client)
	} else {
		r.server = httptest.NewServer(http.HandlerFunc(r.serve(t)))
		t.Cleanup(r.server.Close)
		base, err := url.Parse(r.server.URL)
		if err != nil {
			t.Fatal(err)
		}
		now := linkedAt.Add(48 * time.Hour)
		chat = pacedSlackFixture(t, routedSlackHTTP{r.server.Client(), base}, "synthetic-bot", "T_NATIVE", "U_BOT", &now)
	}
	e.flusher.Chats = anyProviderSessions{session: chatlinks.Session{Provider: provider, ConnectionID: r.connection, TeamID: "T_NATIVE", Address: address, Chat: chat}}
	e.flusher.Lane = r.lane
	err := r.flush(t)
	if len(r.updatesAndCard()) != 1 {
		t.Fatalf("the overview card did not post first: %q (%v)", r.updatesAndCard(), err)
	}
	return r
}

func (r *materialRig) serve(t *testing.T) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var response any
		switch req.URL.Path {
		case "/auth.test":
			user := "U_BOT"
			if req.Header.Get("Authorization") == "Bearer synthetic-personal" {
				user = "U_REP"
			}
			response = map[string]any{"ok": true, "bot_id": "B_NATIVE", "user_id": user, "team_id": "T_NATIVE"}
		case "/conversations.info":
			response = map[string]any{"ok": true, "channel": map[string]any{"id": "C_NATIVE", "is_private": true, "is_member": true, "name": "Pilot"}}
		case "/conversations.members":
			members := []string{"U_BOT", "U_REP"}
			r.mu.Lock()
			if r.widened {
				members = append(members, "U_OUTSIDE")
			}
			r.mu.Unlock()
			response = map[string]any{"ok": true, "members": members}
		case "/users.info":
			id := req.URL.Query().Get("user")
			email := "rep@chat.test"
			if id == "U_OUTSIDE" {
				email = "outside@example.test"
			}
			response = map[string]any{"ok": true, "user": map[string]any{"id": id, "team_id": "T_NATIVE", "is_bot": id == "U_BOT", "real_name": "Rita Rep", "profile": map[string]string{"email": email}}}
		case "/chat.postMessage":
			var sent struct {
				Text string `json:"text"`
			}
			if err := json.NewDecoder(req.Body).Decode(&sent); err != nil {
				t.Error(err)
			}
			r.mu.Lock()
			r.posts = append(r.posts, sent.Text)
			r.mu.Unlock()
			response = map[string]any{"ok": true, "channel": "C_NATIVE", "ts": "1795000000.00000" + string(rune('0'+len(r.posts)))}
		case "/chat.update":
			r.mu.Lock()
			r.updates++
			r.mu.Unlock()
			response = map[string]any{"ok": true, "channel": "C_NATIVE", "ts": "1795000000.000001"}
		default:
			t.Errorf("unexpected native boundary %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}
}

func (r *materialRig) flush(t *testing.T) error {
	t.Helper()
	return r.e.flusher.Flush(principal.WithCorrelationID(context.Background(), ids.NewV7()), r.e.link)
}

func (r *materialRig) updatesAndCard() []string {
	if r.dispact != nil {
		return postTexts(r.dispact)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.posts...)
}

func (r *materialRig) updatesPosted() []string { return r.updatesAndCard()[1:] }

func (r *materialRig) email(t *testing.T, subject, body string) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	r.e.exec(t, `INSERT INTO activity (id, kind, subject, body, audience, source, captured_by) VALUES ($1, 'email', $2, $3, 'workspace', 'manual', 'human:x')`, id, subject, body)
	r.e.exec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, id, r.e.deal)
	return id
}

func (r *materialRig) captured(t *testing.T, id ids.UUID) {
	t.Helper()
	r.e.handle(t, "activity.captured", "activity", id, `{"kind":"email"}`)
}

func (r *materialRig) done(t *testing.T, id ids.UUID) {
	t.Helper()
	r.e.handle(t, "activity.updated", "activity", id, `{"changed_fields":{"is_done":true}}`)
}

func (r *materialRig) itemStates(t *testing.T, activity ids.UUID) (total, consumed, waiting int) {
	t.Helper()
	if err := r.e.owner.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE posted_at IS NOT NULL), count(*) FILTER (WHERE posted_at IS NULL AND retry_at IS NOT NULL) FROM chat_post_item WHERE link_id=$1 AND activity_id=$2`, r.e.link, activity).Scan(&total, &consumed, &waiting); err != nil {
		t.Fatal(err)
	}
	return total, consumed, waiting
}

func eachProvider(t *testing.T, run func(t *testing.T, provider string)) {
	for _, provider := range []string{"slack", "teams", "dispact"} {
		t.Run(provider, func(t *testing.T) { run(t, provider) })
	}
}

func TestImportantChangesPostsOnlyAMaterialEmailOutcome(t *testing.T) {
	eachProvider(t, func(t *testing.T, provider string) {
		r := newMaterialRig(t, provider, chatlinks.VerbosityImportant)
		ask, ack := r.email(t, "Check-in", routineAsk), r.email(t, "Re: Check-in", routineAck)
		r.captured(t, ask)
		r.captured(t, ack)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		if got := r.updatesPosted(); len(got) != 0 {
			t.Fatalf("a routine reschedule and its acknowledgment posted: %q", got)
		}
		for _, id := range []ids.UUID{ask, ack} {
			if total, consumed, _ := r.itemStates(t, id); total != 1 || consumed != 1 {
				t.Fatalf("a skipped email was not consumed: total=%d consumed=%d", total, consumed)
			}
		}

		deadline := r.email(t, "Re: Proposal", deadlineAsk)
		r.captured(t, deadline)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		got := r.updatesPosted()
		if len(got) != 1 {
			t.Fatalf("a deadline change must post once: %q", got)
		}
		post := got[0]
		for _, want := range []string{"14 March", "1 March", "https://crm.test/#/deals/" + r.e.deal.String()} {
			if !strings.Contains(post, want) {
				t.Errorf("post lacks %q: %q", want, post)
			}
		}
		for _, leak := range []string{"Carla Customer", "CEO, Acme", "10% discount", "wrote:", "Friday afternoon is fine"} {
			if strings.Contains(post, leak) {
				t.Errorf("post carries %q from the signature, the quote or the raw body: %q", leak, post)
			}
		}
	})
}

func TestImportantChangesNeverReadsAQuotedDecisionOrASignatureAlone(t *testing.T) {
	eachProvider(t, func(t *testing.T, provider string) {
		r := newMaterialRig(t, provider, chatlinks.VerbosityImportant)
		quoted := r.email(t, "Re: Offer", "> We agree to a 10% discount if you sign by 1 March.\n> Please confirm the proposal deadline.")
		signature := r.email(t, "Re: Offer", "--\nCarla Customer\nCEO, Acme Corp\nTel +49 30 1234")
		r.captured(t, quoted)
		r.captured(t, signature)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		if got := r.updatesPosted(); len(got) != 0 {
			t.Fatalf("a quoted decision or a signature posted: %q", got)
		}
		if r.lane.count() != 0 {
			t.Fatalf("text nobody newly wrote reached the model: %d requests", r.lane.count())
		}
	})
}

func TestImportantChangesJudgesAnEmailOnceWhateverEventsFollow(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	routine := r.email(t, "Check-in", routineAsk)
	material := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, routine)
	r.captured(t, material)
	r.captured(t, material)
	r.done(t, material)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 {
		t.Fatalf("repeat events about one outcome posted %d times: %q", len(got), got)
	}
	r.done(t, material)
	r.done(t, routine)
	r.captured(t, routine)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 {
		t.Fatalf("marking an email done posted a second update: %q", got)
	}
	if total, _, _ := r.itemStates(t, routine); total != 1 {
		t.Fatalf("a later event revived a consumed email: %d items", total)
	}
	if r.lane.count() != 2 {
		t.Fatalf("each email must reach the model once: %d requests", r.lane.count())
	}
}

func TestImportantChangesJudgesAnEmailMarkedDoneBeforeAnyPost(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	material := r.email(t, "Re: Proposal", deadlineAsk)
	r.done(t, material)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "14 March") || strings.Contains(got[0], "Done:") {
		t.Fatalf("completion of a material email: %q", got)
	}
}

func TestImportantChangesHoldsAnEmailItCannotJudgeAndStillSendsTheRest(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	held := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, held)
	r.e.handle(t, "deal.stage_changed", "deal", r.e.deal, `{"to_stage_name":"Proposal"}`)
	r.lane.fail = errors.New("model down")
	r.e.flusher.Lane = nil
	var snooze *river.JobSnoozeError
	if err := r.flush(t); !errors.As(err, &snooze) {
		t.Fatalf("a held email failed the batch instead of waiting for its retry: %v", err)
	}
	got := r.updatesPosted()
	if len(got) != 1 || !strings.Contains(got[0], "Stage moved to Proposal") || strings.Contains(got[0], "deadline") {
		t.Fatalf("the eligible milestone did not go out beside the held email: %q", got)
	}
	if total, consumed, waiting := r.itemStates(t, held); total != 1 || consumed != 0 || waiting != 1 {
		t.Fatalf("the held email must wait for a retry: total=%d consumed=%d waiting=%d", total, consumed, waiting)
	}
	r.e.exec(t, `UPDATE chat_post_item SET retry_at = now() - interval '1 minute' WHERE activity_id = $1`, held)
	r.e.flusher.Lane = r.lane
	r.lane.fail = nil
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 2 || !strings.Contains(got[1], "14 March") {
		t.Fatalf("the held email did not go out once the model answered: %q", got)
	}
}

func TestImportantChangesBlocksANarrowedSourceAndAChangedChannelAudience(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	narrowed := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, narrowed)
	r.e.exec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, narrowed)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 0 || r.lane.count() != 0 {
		t.Fatalf("a narrowed email reached the model or the channel: %q requests=%d", got, r.lane.count())
	}

	widened := r.email(t, "Re: Proposal two", deadlineAsk)
	r.captured(t, widened)
	r.mu.Lock()
	r.widened = true
	r.mu.Unlock()
	err := r.flush(t)
	if err == nil || len(r.updatesPosted()) != 0 {
		t.Fatalf("a changed channel audience still posted: err=%v posts=%q", err, r.updatesPosted())
	}
	if !errors.Is(err, chatlinks.ErrAudienceNeedsReview) && !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a changed audience failed for the wrong reason: %v", err)
	}
}

func TestImportantChangesPreviewMakesTheDecisionDeliveryMakes(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	routine := r.email(t, "Check-in", routineAck)
	material := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, routine)
	r.captured(t, material)
	preview := previewDelivery(t, r.e, r.lane, r.server)
	if preview.PendingUpdates != 1 || preview.ExcludedUpdates != 1 || !strings.Contains(preview.UpdateText, "14 March") {
		t.Fatalf("preview: %+v", preview)
	}
	if total, consumed, _ := r.itemStates(t, routine); total != 1 || consumed != 0 {
		t.Fatalf("a preview consumed an item: %d %d", total, consumed)
	}
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], preview.UpdateText) {
		t.Fatalf("delivery differs from its preview:\n%q\n%q", got, preview.UpdateText)
	}
}

func TestImportantChangesLongAndShortEmailsFollowOneRule(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	long := r.email(t, "Re: Proposal", strings.Repeat("Thanks for the update on the overall plan. ", 80)+"Please note the proposal deadline moves to 14 March.")
	short := r.email(t, "Re: Proposal", "Ok, thanks.")
	r.captured(t, long)
	r.captured(t, short)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	got := r.updatesPosted()
	if len(got) != 1 || !strings.Contains(got[0], "14 March") || strings.Contains(got[0], "Ok, thanks") || strings.Contains(got[0], "overall plan") {
		t.Fatalf("short and long bodies must follow one rule: %q", got)
	}
}

func TestSavedPostingModesKeepTheirMeaning(t *testing.T) {
	t.Run("everything keeps the legacy feed", func(t *testing.T) {
		r := newMaterialRig(t, "slack", chatlinks.VerbosityEverything)
		routine := r.email(t, "Check-in", routineAsk)
		r.captured(t, routine)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "Can we move our check-in") && !strings.Contains(got[0], "move our check-in") {
			t.Fatalf("the legacy Everything mode lost its copy of the email: %q", got)
		}
	})
	t.Run("overview card only posts no email", func(t *testing.T) {
		r := newMaterialRig(t, "slack", chatlinks.VerbositySilent)
		material := r.email(t, "Re: Proposal", deadlineAsk)
		r.captured(t, material)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		if got := r.updatesPosted(); len(got) != 0 || r.lane.count() != 0 {
			t.Fatalf("overview card only posted an email: %q", got)
		}
	})
}

func TestImportantChangesStillPostsMilestonesNotesAndRefreshesTheCard(t *testing.T) {
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.e.handle(t, "activity.captured", "activity", r.e.shared, `{"kind":"note"}`)
	r.e.handle(t, "deal.stage_changed", "deal", r.e.deal, `{"to_stage_name":"Proposal"}`)
	r.e.exec(t, `UPDATE deal SET name='Acme renewal 2027' WHERE id=$1`, r.e.deal)
	r.e.handle(t, "deal.updated", "deal", r.e.deal, `{"changed_fields":{"name":"x"}}`)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	got := r.updatesPosted()
	if len(got) != 1 || !strings.Contains(got[0], "Stage moved to Proposal") || !strings.Contains(got[0], "New note: Shared plan") {
		t.Fatalf("milestone or note lost: %q", got)
	}
	if r.updates != 1 {
		t.Fatalf("the overview card was not refreshed: %d updates", r.updates)
	}
}

func TestTheOlderDispactPathLeavesEmailToHistoryInImportantChanges(t *testing.T) {
	e := setupFlush(t)
	material := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, subject, body, audience, source, captured_by) VALUES ($1, 'email', 'Re: Proposal', $2, 'workspace', 'manual', 'human:x')`, material, deadlineAsk)
	e.exec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id) VALUES ($1, 'deal', $2)`, material, e.deal)
	e.handle(t, "activity.captured", "activity", material, `{"kind":"email"}`)
	e.handle(t, "activity.captured", "activity", e.shared, `{"kind":"note"}`)
	e.flush(t)
	texts := postTexts(e.chat)
	if len(texts) != 2 || strings.Contains(texts[1], "Proposal") || !strings.Contains(texts[1], "New note: Shared plan") {
		t.Fatalf("the older path posted an email it cannot judge, or lost the note: %q", texts)
	}
	var consumed int
	if err := e.owner.QueryRow(context.Background(), `SELECT count(*) FROM chat_post_item WHERE activity_id=$1 AND posted_at IS NOT NULL`, material).Scan(&consumed); err != nil || consumed != 1 {
		t.Fatalf("the withheld email stayed pending: %d %v", consumed, err)
	}
}

func previewDelivery(t *testing.T, e *flushEnv, lane *materialModel, server *httptest.Server) crmcontracts.ChannelDeliveryPreview {
	t.Helper()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	vault := keyvault.NewMemory()
	e.store.WithMemberAuthority(func(ctx context.Context, _ pgx.Tx) (context.Context, error) { return ctx, nil })
	e.store.WithMessenger(func() keyvault.Vault { return vault }, func(_ context.Context, grant chatlinks.MemberGrant, raw []byte) (messaging.Client, error) {
		return slack.New(routedSlackHTTP{server.Client(), base}, string(raw), grant.Workspace, grant.Member), nil
	})
	human := e.member()
	actor, _ := principal.Actor(human)
	actor.SeatType = principal.SeatFull
	human = principal.WithActor(human, actor)
	if _, err := e.store.ConnectMember(human, chatlinks.MemberGrant{Provider: "slack", Workspace: "T_NATIVE", Member: "U_REP"}, []byte("synthetic-personal")); err != nil {
		t.Fatal(err)
	}
	filer := Filer{Pool: e.pool, Store: e.store, Chats: e.flusher.Chats, Lane: lane, Activities: activities.NewStore(e.db())}
	preview, err := filer.PreviewDelivery(human, "deal", e.deal)
	if err != nil {
		t.Fatal(err)
	}
	return preview
}
