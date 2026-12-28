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

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/chatlinks/slack"
	"github.com/margince/margince/backend/internal/platform/keyvault"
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
	mu          sync.Mutex
	requests    []model.Request
	fail        error
	beforeReply func()
	// summary replaces the outcome of a material answer when set.
	summary string
	// once answers a material email only the first time it is asked.
	once bool
}

func (m *materialModel) Complete(_ context.Context, request model.Request) (model.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, request)
	if m.beforeReply != nil {
		m.beforeReply()
	}
	if m.fail != nil {
		return model.Response{}, m.fail
	}
	content := request.Messages[0].Content
	if strings.Contains(request.System, "whatever it says") {
		encoded, err := json.Marshal(map[string]any{"relevant": true, "reason": "shared", "title": "Update", "summary": "The customer asked about the check-in time.", "decisions": []string{}, "open_questions": []string{}})
		if strings.Contains(content, "proposal deadline") {
			encoded, err = json.Marshal(map[string]any{"relevant": true, "reason": "shared", "title": "Update", "summary": "The customer asks to move the proposal deadline to 14 March.", "decisions": []string{}, "open_questions": []string{}})
		}
		return model.Response{Text: string(encoded)}, err
	}
	if strings.Contains(content, "proposal deadline") && (!m.once || len(m.requests) <= 1) {
		summary := "The customer asks to move the proposal deadline from 1 March to 14 March; legal review is the reason and no one has accepted yet."
		if m.summary != "" {
			summary = m.summary
		}
		encoded, err := json.Marshal(map[string]any{"relevant": true, "reason": "deadline change", "title": "Deadline moved", "summary": summary, "decisions": []string{}, "open_questions": []string{}})
		return model.Response{Text: string(encoded)}, err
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

// slackRewrite is one chat.update: the message it targets and its new text.
type slackRewrite struct {
	TS   string `json:"ts"`
	Text string `json:"text"`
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
	blocks     []json.RawMessage
	postedTS   []string
	rewrites   []slackRewrite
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
	e.exec(t, `UPDATE chat_link SET provider=$2,channel_slug=$4,verbosity=$3,native_identity=($2='dispact') WHERE id=$1`, e.link, provider, verbosity, slug)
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
				Blocks json.RawMessage `json:"blocks"`
				Text   string          `json:"text"`
			}
			if err := json.NewDecoder(req.Body).Decode(&sent); err != nil {
				t.Error(err)
			}
			r.mu.Lock()
			r.posts = append(r.posts, sent.Text)
			r.blocks = append(r.blocks, sent.Blocks)
			ts := "1795000000.00000" + string(rune('0'+len(r.posts)))
			r.postedTS = append(r.postedTS, ts)
			r.mu.Unlock()
			response = map[string]any{"ok": true, "channel": "C_NATIVE", "ts": ts}
		case "/chat.update":
			var rewrite slackRewrite
			if err := json.NewDecoder(req.Body).Decode(&rewrite); err != nil {
				t.Error(err)
			}
			r.mu.Lock()
			r.rewrites = append(r.rewrites, rewrite)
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
	err := r.e.flusher.Flush(principal.WithCorrelationID(context.Background(), ids.NewV7()), r.e.link)
	var reasons []string
	rows, qerr := r.e.owner.Query(context.Background(), `SELECT coalesce(last_error,'') FROM chat_post_item WHERE link_id=$1 AND last_error IS NOT NULL`, r.e.link)
	if qerr == nil {
		reasons, _ = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if len(reasons) > 0 {
		t.Logf("held items: %v", reasons)
	}
	return err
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

func (r *materialRig) checkLastFooter(t *testing.T, post, target string) {
	t.Helper()
	if r.dispact != nil {
		if strings.Count(post, target) != 1 || !strings.HasSuffix(post, "[Written by Margince]("+target+")") {
			t.Errorf("unexpected Dispact footer: %q", post)
		}
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var blocks []struct {
		Elements []struct {
			Elements []struct{ Type, URL, Text string }
		}
	}
	if err := json.Unmarshal(r.blocks[len(r.blocks)-1], &blocks); err != nil {
		t.Fatal(err)
	}
	var links []string
	for _, block := range blocks {
		for _, section := range block.Elements {
			for _, part := range section.Elements {
				if part.Type == "link" {
					links = append(links, part.Text+" "+part.URL)
				}
			}
		}
	}
	if len(links) != 1 || links[0] != "Written by Margince "+target || strings.Contains(post, target) || !strings.HasSuffix(post, "Written by Margince") {
		t.Errorf("unexpected native footer: %q, %v", post, links)
	}
}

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
	t.Parallel()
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
		r.checkLastFooter(t, post, "https://crm.test/#/deals/"+r.e.deal.String()+"?entry="+deadline.String())
		for _, want := range []string{"14 March", "1 March"} {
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	// Only a member's review clears a changed audience, so the flush ends
	// without an error for a retry and records why it waits.
	err := r.flush(t)
	if len(r.updatesPosted()) != 0 || err != nil {
		t.Fatalf("a changed channel audience: err=%v posts=%q; want no error and no post", err, r.updatesPosted())
	}
	var reason *string
	if err := r.e.owner.QueryRow(context.Background(), `SELECT last_post_error FROM chat_link WHERE id=$1`, r.e.link).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason == nil || *reason != "audience_changed" {
		t.Fatalf("a changed audience ended the flush without waiting for review: reason=%v", reason)
	}
}

func TestImportantChangesPreviewMakesTheDecisionDeliveryMakes(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	t.Run("all updates posts a routine email as a short summary", func(t *testing.T) {
		r := newMaterialRig(t, "slack", chatlinks.VerbosityEverything)
		routine := r.email(t, "Check-in", routineAsk)
		r.captured(t, routine)
		if err := r.flush(t); err != nil {
			t.Fatal(err)
		}
		got := r.updatesPosted()
		if len(got) != 1 || !strings.Contains(got[0], "Email update: The customer asked about the check-in time.") || strings.Contains(got[0], "Hi Alex") || strings.Contains(got[0], "Check-in") {
			t.Fatalf("All updates posted the email text instead of its summary: %q", got)
		}
		r.checkLastFooter(t, got[0], "https://crm.test/#/deals/"+r.e.deal.String()+"?entry="+routine.String())
	})
	t.Run("all updates holds an email it cannot summarize", func(t *testing.T) {
		r := newMaterialRig(t, "slack", chatlinks.VerbosityEverything)
		r.e.flusher.Lane = nil
		quoted := r.email(t, "Re: Proposal", deadlineAsk)
		r.captured(t, quoted)
		var snooze *river.JobSnoozeError
		if err := r.flush(t); err != nil && !errors.As(err, &snooze) {
			t.Fatal(err)
		}
		if got := r.updatesPosted(); len(got) != 0 {
			t.Fatalf("an email with no summary was posted: %q", got)
		}
		if _, consumed, waiting := r.itemStates(t, quoted); consumed != 0 || waiting != 1 {
			t.Fatalf("consumed=%d waiting=%d; want the email held for a retry", consumed, waiting)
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
	t.Parallel()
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
	if len(r.rewrites) != 1 || r.rewrites[0].TS != r.postedTS[0] {
		t.Fatalf("the overview card was not refreshed: %+v", r.rewrites)
	}
}

func TestTheOlderDispactPathLeavesEmailToHistoryInImportantChanges(t *testing.T) {
	t.Parallel()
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

func previewDelivery(t *testing.T, e *flushEnv, lane *materialModel, server *httptest.Server) connectorsapi.ChannelDeliveryPreview {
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

func TestImportantChangesConsumesAnEmailMovedToAnotherRecord(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	other := r.e.seedDeal(t, "Other deal", nil)
	moved := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, moved)
	r.e.exec(t, `UPDATE activity_link SET deal_id=$2 WHERE activity_id=$1`, moved, other)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 0 || r.lane.count() != 0 {
		t.Fatalf("an email moved to another deal reached the first channel or the model: %q requests=%d", got, r.lane.count())
	}
	if total, consumed, _ := r.itemStates(t, moved); total != 1 || consumed != 1 {
		t.Fatalf("the moved email was not consumed: %d %d", total, consumed)
	}
}

func TestImportantChangesPostsNothingWhenTheEmailNarrowsAfterTheJudgement(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	r.lane.beforeReply = func() { r.e.exec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, email) }
	if err := r.flush(t); err == nil {
		t.Fatal("a source narrowed after the judgement was not noticed")
	}
	r.lane.beforeReply = nil
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 0 {
		t.Fatalf("a narrowed email posted: %q", got)
	}
}

func TestImportantChangesRechecksASkippedEmailThatChangesDuringItsJudgement(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	email := r.email(t, "Re: Proposal", routineAsk)
	r.captured(t, email)
	r.lane.beforeReply = func() { r.e.exec(t, `UPDATE activity SET body=$2 WHERE id=$1`, email, deadlineAsk) }
	if err := r.flush(t); err == nil {
		t.Fatal("an email changed while it was judged was consumed without a recheck")
	}
	if total, consumed, _ := r.itemStates(t, email); total != 1 || consumed != 0 {
		t.Fatalf("the changed email left the queue: %d %d", total, consumed)
	}
	r.lane.beforeReply = nil
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "14 March") {
		t.Fatalf("the changed email was not judged again: %q", got)
	}
}

// An outcome that carries the email's text is no usable summary: the email is
// held for a retry and never posted.
func TestImportantChangesHoldsAnOutcomeThatCarriesEmailText(t *testing.T) {
	t.Parallel()
	for name, summary := range map[string]string{
		"address": "The proposal deadline moves to 14 March; write to carla@acme.example.",
		"phone":   "The proposal deadline moves to 14 March; call +49 30 1234567.",
		"link":    "The proposal deadline moves to 14 March, see https://evil.example/x.",
		"copy":    "We need the proposal deadline moved from 1 March to 14 March, because our legal review will not finish earlier.",
	} {
		t.Run(name, func(t *testing.T) {
			r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
			r.lane.summary = summary
			email := r.email(t, "Re: Proposal", deadlineAsk)
			r.captured(t, email)
			var snooze *river.JobSnoozeError
			if err := r.flush(t); err != nil && !errors.As(err, &snooze) {
				t.Fatal(err)
			}
			if got := r.updatesPosted(); len(got) != 0 {
				t.Fatalf("an outcome with email text posted: %q", got)
			}
			if total, consumed, waiting := r.itemStates(t, email); total != 1 || consumed != 0 || waiting != 1 {
				t.Fatalf("the rejected outcome was not held for a retry: total=%d consumed=%d waiting=%d", total, consumed, waiting)
			}
		})
	}
}

func TestImportantChangesNeverPostsTheSubject(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	email := r.email(t, "Re: call +49 30 1234567 at Hauptstrasse 5, Berlin", deadlineAsk)
	r.captured(t, email)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	got := r.updatesPosted()
	if len(got) != 1 || strings.Contains(got[0], "1234567") || strings.Contains(got[0], "Hauptstrasse") || !strings.Contains(got[0], "Email update: ") {
		t.Fatalf("the subject reached the post: %q", got)
	}
}

func TestImportantChangesKeepsThePreviewJudgementAtDelivery(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.lane.once = true
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	preview := previewDelivery(t, r.e, r.lane, r.server)
	if preview.PendingUpdates != 1 {
		t.Fatalf("preview: %+v", preview)
	}
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], preview.UpdateText) {
		t.Fatalf("delivery did not keep the previewed judgement: %q vs %q", got, preview.UpdateText)
	}
	if r.lane.count() != 1 {
		t.Fatalf("the model was asked again after the preview: %d", r.lane.count())
	}
}

func TestImportantChangesJudgesAgainWhenTheSourceChanges(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.lane.once = true
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	previewDelivery(t, r.e, r.lane, r.server)
	r.e.exec(t, `UPDATE activity SET body=replace(body,'14 March','21 March') WHERE id=$1`, email)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if r.lane.count() != 2 || len(r.updatesPosted()) != 0 {
		t.Fatalf("a changed source kept its old judgement: requests=%d posts=%q", r.lane.count(), r.updatesPosted())
	}
}

func TestImportantChangesGivesUpOnAnEmailItCannotJudge(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.e.flusher.Lane = nil
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	r.e.exec(t, `UPDATE chat_post_item SET detail = jsonb_build_object('holds', $2::int) WHERE activity_id=$1`, email, materialAttemptLimit-1)
	if err := r.flush(t); err != nil {
		t.Fatalf("giving up must not fail the flush: %v", err)
	}
	if total, consumed, waiting := r.itemStates(t, email); total != 1 || consumed != 1 || waiting != 0 {
		t.Fatalf("the unjudgeable email kept retrying: %d %d %d", total, consumed, waiting)
	}
	if got := r.updatesPosted(); len(got) != 0 {
		t.Fatalf("an unjudged email posted: %q", got)
	}
}

func TestImportantChangesRewriteHoldsAnEmailItCannotJudge(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.e.store.WithMemberAuthority(func(ctx context.Context, _ pgx.Tx) (context.Context, error) { return ctx, nil })
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	r.e.handle(t, "activity.captured", "activity", r.e.shared, `{"kind":"note"}`)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "14 March") || !strings.Contains(got[0], "Shared plan") {
		t.Fatalf("setup: %q", got)
	}
	r.e.exec(t, `UPDATE activity SET body=replace(body,'14 March','21 March') WHERE id=$1`, email)
	r.e.flusher.Lane = nil
	r.e.exec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, r.e.shared)
	r.e.handle(t, "activity.updated", "activity", r.e.shared, `{"changed_fields":{"audience":"participants"}}`)
	if err := r.flush(t); err != nil {
		t.Fatalf("a rewrite with an unjudgeable email failed: %v", err)
	}
	if text, ok := r.rewriteOf("Shared plan"); !ok || strings.Contains(text, "Shared plan") {
		t.Fatalf("the withdrawn note stayed in the posted message: rewritten=%v %q", ok, text)
	}
}

// rewriteOf is the last chat.update text of the post that first showed marker.
func (r *materialRig) rewriteOf(marker string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	target := ""
	for i, text := range r.posts {
		if strings.Contains(text, marker) {
			target = r.postedTS[i]
			break
		}
	}
	text, found := "", false
	for _, rewrite := range r.rewrites {
		if target != "" && rewrite.TS == target {
			text, found = rewrite.Text, true
		}
	}
	return text, found
}

func (r *materialRig) judgement(t *testing.T, activity ids.UUID) (detail string, hasJudgement bool) {
	t.Helper()
	if err := r.e.owner.QueryRow(context.Background(), `SELECT detail::text, jsonb_typeof(detail)='object' AND jsonb_exists(detail,'judgement') FROM chat_post_item WHERE link_id=$1 AND activity_id=$2`, r.e.link, activity).Scan(&detail, &hasJudgement); err != nil {
		t.Fatal(err)
	}
	return detail, hasJudgement
}

func TestImportantChangesKeepsTheOutcomeOnAPostedItem(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	previewDelivery(t, r.e, r.lane, r.server)
	if detail, has := r.judgement(t, email); !has || !strings.Contains(detail, "14 March") {
		t.Fatalf("the previewed outcome was not kept for delivery: %s", detail)
	}
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 {
		t.Fatalf("setup: %q", got)
	}
	if detail, has := r.judgement(t, email); !has || !strings.Contains(detail, "14 March") || !strings.Contains(detail, `"post": true`) {
		t.Fatalf("a posted item must keep its decision and outcome: %s", detail)
	}
}

func TestImportantChangesRewriteKeepsAPostedEmailLineWithNoModel(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	r.e.store.WithMemberAuthority(func(ctx context.Context, _ pgx.Tx) (context.Context, error) { return ctx, nil })
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	r.e.handle(t, "activity.captured", "activity", r.e.shared, `{"kind":"note"}`)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 1 || !strings.Contains(got[0], "14 March") || !strings.Contains(got[0], "Shared plan") {
		t.Fatalf("setup: %q", got)
	}
	r.e.flusher.Lane = nil
	r.e.exec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, r.e.shared)
	r.e.handle(t, "activity.updated", "activity", r.e.shared, `{"changed_fields":{"audience":"participants"}}`)
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	text, ok := r.rewriteOf("Shared plan")
	if !ok || strings.Contains(text, "Shared plan") || !strings.Contains(text, "Email update:") || !strings.Contains(text, "14 March") {
		t.Fatalf("the rewrite must drop the withdrawn note and keep the posted email line: rewritten=%v %q", ok, text)
	}
}

func TestImportantChangesWithdrawLeavesNoOutcomeOnAPostedItem(t *testing.T) {
	t.Parallel()
	for name, narrow := range map[string]func(r *materialRig, email ids.UUID){
		"audience narrowed": func(r *materialRig, email ids.UUID) {
			r.e.exec(t, `UPDATE activity SET audience='participants' WHERE id=$1`, email)
			r.e.handle(t, "activity.updated", "activity", email, `{"changed_fields":{"audience":"participants"}}`)
		},
		"erased": func(r *materialRig, email ids.UUID) { r.erase(t, email) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
			r.e.store.WithMemberAuthority(func(ctx context.Context, _ pgx.Tx) (context.Context, error) { return ctx, nil })
			email := r.email(t, "Re: Proposal", deadlineAsk)
			r.captured(t, email)
			if err := r.flush(t); err != nil {
				t.Fatal(err)
			}
			if detail, has := r.judgement(t, email); !has || !strings.Contains(detail, "14 March") {
				t.Fatalf("setup: the posted item kept no outcome: %s", detail)
			}
			narrow(r, email)
			if detail, has := r.judgement(t, email); has || strings.Contains(detail, "14 March") {
				t.Fatalf("a withdrawn posted item kept its outcome: %s", detail)
			}
		})
	}
}

// erase restricts the email the way an erasure request does.
func (r *materialRig) erase(t *testing.T, email ids.UUID) {
	t.Helper()
	r.e.exec(t, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
		VALUES ($1, 'controller_pin', now(), 'Privacy desk', 'erasure request')`, email)
	r.e.exec(t, `UPDATE activity SET restricted_at = now(), archived_at = now(), restricted_reason = 'erasure request',
		restricted_until = now() + interval '1 year', retention_class = 'commercial_correspondence', retention_class_at = now()
		WHERE id = $1`, email)
	restricted := eventsapi.PublicEventRetentionRestricted{}
	r.e.handle(t, restricted.EventType(), restricted.EntityType(), email, `{"action":"restrict"}`)
}

func TestImportantChangesErasureRemovesAPendingOutcome(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	email := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, email)
	previewDelivery(t, r.e, r.lane, r.server)
	if _, has := r.judgement(t, email); !has {
		t.Fatal("setup: no judgement kept")
	}
	r.erase(t, email)
	detail, has := r.judgement(t, email)
	if has || strings.Contains(detail, "14 March") {
		t.Fatalf("an erased email left its outcome on the item: %s", detail)
	}
	if err := r.flush(t); err != nil {
		t.Fatal(err)
	}
	if got := r.updatesPosted(); len(got) != 0 {
		t.Fatalf("an erased email posted: %q", got)
	}
}

// A batch that posts nothing still names its post by an item it carried. An
// email held for the model's retry stays pending and never names that post.
func TestANoMessagePostIsNamedByAnItemItCarried(t *testing.T) {
	t.Parallel()
	r := newMaterialRig(t, "slack", chatlinks.VerbosityImportant)
	held := r.email(t, "Re: Proposal", deadlineAsk)
	r.captured(t, held)
	other := r.e.seedDeal(t, "Other deal", nil)
	moved := r.email(t, "Re: Terms", deadlineAsk)
	r.captured(t, moved)
	r.e.exec(t, `UPDATE activity_link SET deal_id=$2 WHERE activity_id=$1`, moved, other)
	r.e.flusher.Lane = nil
	var snooze *river.JobSnoozeError
	if err := r.flush(t); err != nil && !errors.As(err, &snooze) {
		t.Fatal(err)
	}

	var movedItem, postID ids.UUID
	var heldPost *ids.UUID
	if err := r.e.pool.QueryRow(context.Background(), `SELECT
		(SELECT post_id FROM chat_post_item WHERE activity_id = $1),
		(SELECT id FROM chat_post_item WHERE activity_id = $2),
		(SELECT post_id FROM chat_post_item WHERE activity_id = $2)`, held, moved).Scan(&heldPost, &movedItem, &postID); err != nil {
		t.Fatal(err)
	}
	if postID != movedItem {
		t.Errorf("the consumed batch is named %s, want the moved email's own item %s", postID, movedItem)
	}
	if heldPost != nil {
		t.Errorf("the held email was stamped with post %s, want it unposted", *heldPost)
	}
}
