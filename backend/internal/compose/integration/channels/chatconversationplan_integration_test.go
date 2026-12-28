// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

var planAdminPerms = principal.Permissions{
	RoleKeys: []string{"admin"},
	Objects: map[string]principal.ObjectGrant{
		"channel_connection": {Create: true, Read: true, Update: true, Delete: true},
		"automation":         {Create: true, Read: true, Update: true, Delete: true},
		"activity":           {Create: true, Read: true, Update: true, Delete: true},
		"contact":            {Create: true, Read: true, Update: true, Delete: true},
	},
	RowScope: principal.RowScopeAll,
}

// planEnv is a held Zalo OA read by Team1 (Rep1 and Rep2), its capture sink,
// the real workflow engine and the account's plan settings.
type planEnv struct {
	replyWorkEnv
	link     ids.UUID
	sink     *capture.Sink
	admin    context.Context
	settings capture.ChatConversationSettings
	plan     *commonapi.Automation
	seen     int64
	message  int
}

func newPlanEnv(t *testing.T) *planEnv {
	t.Helper()
	r := newReplyWorkEnv(t)
	// The engine checks stored roles each time a plan fires: the owner's
	// grants, and whether the reader team may read the conversation.
	r.e.GrantRole(t, r.e.AdminUser, "admin")
	r.e.GrantRoleToEach(t, "rep", r.e.Rep1, r.e.Rep2, r.e.Rep3)
	return &planEnv{
		replyWorkEnv: r,
		link:         replyWorkConnection(t, r, zalo.Provider),
		sink:         compose.NewCaptureSink(r.e.Pool, compose.CaptureConfig{}),
		admin:        r.e.As(r.e.AdminUser, nil, planAdminPerms),
		settings:     compose.NewChatConversationSettings(r.e.DB()),
	}
}

func (p *planEnv) policy(mode commonapi.WebsiteInquiryMode, coordinator ids.UUID, pool ...ids.UUID) connectorsapi.ChatConversationPolicy {
	owners := make([]openapi_types.UUID, 0, len(pool))
	for _, id := range pool {
		owners = append(owners, openapi_types.UUID(id))
	}
	return connectorsapi.ChatConversationPolicy{
		ChatAccountId: openapi_types.UUID(p.link), Mode: mode, CoordinatorId: openapi_types.UUID(coordinator),
		Routing: commonapi.LeadRoutingConfig{Owners: &owners}, DueInDays: 2, Timezone: "Asia/Ho_Chi_Minh",
	}
}

// save creates the plan, or edits the saved one, and turns it on.
func (p *planEnv) save(t *testing.T, policy connectorsapi.ChatConversationPolicy) error {
	t.Helper()
	req := connectorsapi.ChatConversationHandlingRequest{Name: "Zalo conversations", Policy: policy, Enabled: true}
	if p.plan != nil {
		version := commonapi.RowVersion(*p.plan.Version)
		req.AutomationId, req.AutomationVersion = &p.plan.Id, &version
	}
	saved, err := p.settings.Save(p.admin, p.link, req)
	if err == nil {
		p.plan = saved.Automation
	}
	return err
}

// write files one inbound Zalo message from customer through the live link and
// the real sink. It then runs the workflow engine over the events raised.
func (p *planEnv) write(t *testing.T, customer string) {
	t.Helper()
	p.message++
	ctx := sinkConnectorCtx(p.e)
	actor, _ := principal.Actor(ctx)
	actor.ID = "connector:" + zalo.Provider
	ctx = principal.WithActor(ctx, actor)
	// The engine skips an event dated before its plan was turned on.
	at := clocktest.Now(t).Add(time.Second)
	live, err := capture.FileThroughLiveChatLink(ctx, p.e.Pool, p.link.String(), ids.Nil, func(_ pgx.Tx, link capture.LiveChatLink) error {
		binding, msg, err := zaloCustomerMessage(link.ChatLink, customer, p.message, at)
		if err != nil {
			return err
		}
		_, err = capture.FileChatMessage(ctx, p.sink, binding, msg)
		return err
	})
	if err != nil || !live {
		t.Fatalf("file message %d from %s: %v (live %t)", p.message, customer, err, live)
	}
	p.runEngine(t)
}

func zaloCustomerMessage(link connector.ChatLink, customer string, n int, at time.Time) (connector.ChatBinding, connector.ChatMessage, error) {
	ev, err := zalo.Decode(fmt.Appendf(nil, `{"event_name":"user_send_text","timestamp":%q,"sender":{"id":%q,"display_name":"Customer %s"},"recipient":{"id":%q,"display_name":"Shop"},"message":{"msg_id":%q,"text":"hello"}}`,
		strconv.FormatInt(at.UnixMilli(), 10), customer, customer, replyAccount, strconv.Itoa(n)))
	if err != nil {
		return connector.ChatBinding{}, connector.ChatMessage{}, err
	}
	chat, err := zalo.ChatMessage(ev)
	return zalo.ChatBinding(ev, link), chat, err
}

func (p *planEnv) runEngine(t *testing.T) {
	t.Helper()
	type staged struct {
		seq      int64
		envelope kevents.Envelope
	}
	var pending []staged
	if err := database.WithTx(context.Background(), p.e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `SELECT seq, envelope FROM event_outbox WHERE seq > $1 AND envelope->>'type' IN ('activity.captured', 'activity.updated') ORDER BY seq`, p.seen)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var one staged
			var raw []byte
			if err := rows.Scan(&one.seq, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &one.envelope); err != nil {
				return err
			}
			pending = append(pending, one)
		}
		return rows.Err()
	}); err != nil {
		t.Fatal(err)
	}
	engine := compose.NewWorkflowEngine(p.e.DB())
	for _, one := range pending {
		p.seen = one.seq
		if err := engine.HandleEvent(context.Background(), one.envelope); err != nil {
			t.Fatalf("engine on %s: %v", one.envelope.Type, err)
		}
	}
}

// conversation is the customer's open reply task and the contact it is filed on.
type conversation struct {
	task, contact ids.UUID
	holder, owner *ids.UUID
	due           *time.Time
	receivedAt    time.Time
}

func (p *planEnv) conversation(t *testing.T, customer string) conversation {
	t.Helper()
	var c conversation
	err := database.WithTx(context.Background(), p.e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT task.id, task.assignee_id, task.due_at, source.occurred_at, c.id, c.owner_id
			FROM activity task JOIN activity source ON source.id = task.source_activity_id
			JOIN activity_link filing ON filing.activity_id = task.id AND filing.contact_id IS NOT NULL
			JOIN contact c ON c.id = filing.contact_id
			JOIN contact_channel_identity identity ON identity.contact_id = c.id AND identity.channel_user_id = $2
			WHERE task.business_chat_link_id = $1 AND task.kind = 'task' AND task.source_system = $3 AND NOT task.is_done`,
			p.link, customer, provenance.BusinessReplyTaskSource).Scan(&c.task, &c.holder, &c.due, &c.receivedAt, &c.contact, &c.owner)
	})
	if err != nil {
		t.Fatalf("read %s's open conversation: %v", customer, err)
	}
	return c
}

// answer closes the customer's open reply task, as a reply from the account does.
func (p *planEnv) answer(t *testing.T, customer string) {
	t.Helper()
	p.e.WsExec(t, `UPDATE activity SET is_done = true, done_at = now() WHERE id = $1`, p.conversation(t, customer).task)
}

func (p *planEnv) expectHeldBy(t *testing.T, c conversation, holder ids.UUID, policy connectorsapi.ChatConversationPolicy) {
	t.Helper()
	if c.holder == nil || *c.holder != holder {
		t.Fatalf("reply task held by %v, want %s", c.holder, holder)
	}
	due, _, err := automation.ChatConversationDueAt(policy, c.receivedAt, zalo.Provider)
	if err != nil || c.due == nil || !c.due.Equal(due) {
		t.Fatalf("reply task due %v, want %v (%v)", c.due, due, err)
	}
}

func TestAPlanSavedByAnAdminOutsideTheReaderTeamHandsOutThroughTheAudienceGate(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	if n := p.e.WsCount(t, `SELECT count(*) FROM team_membership WHERE team_id = $1 AND user_id = $2`, p.e.Team1, p.e.AdminUser); n != 0 {
		t.Fatal("the admin who saves the plan reads the held account, so this proves nothing")
	}
	policy := p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep1)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	p.write(t, "940001")
	p.expectHeldBy(t, p.conversation(t, "940001"), p.e.Rep1, policy)
	// The holder hears about the chat in their notifications, under the customer.
	held := p.conversation(t, "940001")
	if n := p.e.WsCount(t, `SELECT count(*) FROM notice WHERE recipient_user_id = $1 AND kind = 'chat_reply_assigned'
		AND target_type = 'contact' AND target_id = $2`, p.e.Rep1, held.contact); n != 1 {
		t.Fatalf("%d notices told the holder about the handed-out chat, want 1", n)
	}
	var subject, body string
	if err := p.e.Pool.QueryRow(context.Background(), `SELECT subject, body FROM notice WHERE recipient_user_id = $1 AND kind = 'chat_reply_assigned'`,
		p.e.Rep1).Scan(&subject, &body); err != nil {
		t.Fatal(err)
	}
	if subject != "Customer 940001 is waiting for your reply" || !strings.Contains(body, "Reply in Margince or in Zalo ") {
		t.Errorf("the notice reads %q / %q, want the contact and the network named", subject, body)
	}
	if n := p.e.WsCount(t, `SELECT count(*) FROM workflow_run WHERE handler = $1 AND status = 'applied'`, automation.ChatConversationRecipe); n != 1 {
		t.Fatalf("%d applied runs of the plan, want the one hand-out", n)
	}
}

func TestAHolderWhoCannotOpenTheContactIsToldOfTheChatUnnamed(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	p.e.WsExec(t, `WITH chats AS (
		  INSERT INTO role (key, name, permissions)
		  SELECT 'chat_answerer', 'Chat answerer', permissions #- '{objects,contact}' FROM role WHERE key = 'rep' AND is_system
		  RETURNING id)
		UPDATE role_assignment SET role_id = (SELECT id FROM chats) WHERE user_id = $1`, p.e.Rep2)
	policy := p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep2)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	p.write(t, "960001")
	held := p.conversation(t, "960001")
	p.expectHeldBy(t, held, p.e.Rep2, policy)

	member, err := authz.MemberPrincipal(p.admin, identity.NewServiceFor(p.e.DB()), p.e.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	_, err = contacts.NewStore(p.e.DB()).GetContact(principal.WithActor(p.admin, member), ids.From[ids.ContactKind](held.contact), storekit.LiveOnly)
	if !errors.Is(err, apperrors.ErrPermissionDenied) && !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the holder opens the customer (%v), so this proves nothing", err)
	}
	var subject string
	if err := p.e.Pool.QueryRow(context.Background(), `SELECT subject FROM notice WHERE recipient_user_id = $1 AND kind = 'chat_reply_assigned'`,
		p.e.Rep2).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	if subject != "A contact is waiting for your reply" {
		t.Errorf("the holder's notice reads %q, want the contact they cannot open left unnamed", subject)
	}
}

func TestAChatPlanGivesANewCustomerAnOwnerAndTheirReplyTask(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	policy := p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep2, p.e.Rep1)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	p.write(t, "900001")
	first := p.conversation(t, "900001")
	p.expectHeldBy(t, first, p.e.Rep1, policy)
	if n := p.e.WsCount(t, `SELECT count(*) FROM workflow_run WHERE handler = $1 AND status = 'skipped'`, automation.ChatConversationRecipe); n != 0 {
		t.Fatalf("the customer's message left %d skipped runs in the plan's history", n)
	}
	if first.owner == nil || *first.owner != p.e.Rep1 {
		t.Fatalf("new customer owned by %v, want the plan's colleague", first.owner)
	}
	p.write(t, "900001")
	if again := p.conversation(t, "900001"); again.task != first.task {
		t.Fatal("a second message opened a second task beside the conversation's own")
	}

	// The customer's owner keeps them: a new conversation goes to Rep1 although
	// the plan now names Rep2.
	p.answer(t, "900001")
	policy = p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep2)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("edit the plan: %v", err)
	}
	p.write(t, "900001")
	p.expectHeldBy(t, p.conversation(t, "900001"), p.e.Rep1, policy)

	// An owner outside the reader team cannot read a held account. The plan
	// gives the task to its colleague and leaves the owner as it is.
	p.answer(t, "900001")
	p.e.WsExec(t, `UPDATE contact SET owner_id = $1 WHERE id = $2`, p.e.Rep3, first.contact)
	p.write(t, "900001")
	outsider := p.conversation(t, "900001")
	p.expectHeldBy(t, outsider, p.e.Rep2, policy)
	if outsider.owner == nil || *outsider.owner != p.e.Rep3 {
		t.Fatalf("routing moved the customer from their owner to %v", outsider.owner)
	}
}

func TestARotatingChatPlanSpreadsConversationsAndSkipsAFormerReader(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	policy := p.policy(commonapi.WebsiteInquiryModeRotate, p.e.Rep1, p.e.Rep1, p.e.Rep2)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	held := map[ids.UUID]int{}
	for _, customer := range []string{"910001", "910002", "910003", "910004"} {
		p.write(t, customer)
		c := p.conversation(t, customer)
		if c.holder == nil {
			t.Fatalf("%s's task went to nobody", customer)
		}
		held[*c.holder]++
	}
	if held[p.e.Rep1] != 2 || held[p.e.Rep2] != 2 {
		t.Fatalf("rotation spread %v, want two each", held)
	}

	p.e.WsExec(t, `DELETE FROM team_membership WHERE team_id = $1 AND user_id = $2`, p.e.Team1, p.e.Rep2)
	for _, customer := range []string{"910005", "910006"} {
		p.write(t, customer)
		p.expectHeldBy(t, p.conversation(t, customer), p.e.Rep1, policy)
	}
}

func TestAChatThePlanGaveNobodyIsOfferedAgainWhenTheCustomerWritesAgain(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	policy := p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep1)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	p.e.WsExec(t, `DELETE FROM team_membership WHERE team_id = $1 AND user_id = $2`, p.e.Team1, p.e.Rep1)
	p.write(t, "950001")
	if c := p.conversation(t, "950001"); c.holder != nil {
		t.Fatalf("a colleague who no longer reads the account was given the chat: %s", *c.holder)
	}

	p.e.WsExec(t, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, p.e.Team1, p.e.Rep1)
	p.write(t, "950001")
	p.expectHeldBy(t, p.conversation(t, "950001"), p.e.Rep1, policy)

	// Once held, later messages leave the plan's history alone.
	runs := p.e.WsCount(t, `SELECT count(*) FROM workflow_run WHERE handler = $1`, automation.ChatConversationRecipe)
	p.write(t, "950001")
	if n := p.e.WsCount(t, `SELECT count(*) FROM workflow_run WHERE handler = $1`, automation.ChatConversationRecipe); n != runs {
		t.Fatalf("a message on a held chat added %d plan runs", n-runs)
	}
}

func TestWithoutAChatPlanANewCustomerStaysOwnerlessAndTheTaskUnassigned(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	p.write(t, "920001")
	c := p.conversation(t, "920001")
	if c.holder != nil || c.owner != nil || c.due != nil {
		t.Fatalf("no plan still handed out work: holder %v, owner %v, due %v", c.holder, c.owner, c.due)
	}
}

func TestAChatPlanNamesOnlyReadersOfTheAccount(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	handling, err := p.settings.Get(p.admin, p.link)
	if err != nil {
		t.Fatalf("read the account's plan: %v", err)
	}
	offered := map[ids.UUID]bool{}
	for _, id := range handling.ReaderIds {
		offered[ids.UUID(id)] = true
	}
	if !offered[p.e.Rep1] || !offered[p.e.Rep2] || offered[p.e.Rep3] {
		t.Fatalf("the plan offers %v, want the reader team's Rep1 and Rep2 and not Rep3", handling.ReaderIds)
	}
	err = p.save(t, p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep3))
	if field, ok := errors.AsType[*automation.ParamError](err); !ok || field.Field != "params.routing.owners" {
		t.Fatalf("a colleague outside the reader team was saved: %v", err)
	}
	rep := p.e.As(p.e.Rep1, []ids.UUID{p.e.Team1}, replyReaderPerms)
	if _, err := p.settings.Save(rep, p.link, connectorsapi.ChatConversationHandlingRequest{
		Name: "mine", Policy: p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep1), Enabled: true,
	}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a reader saved the account's plan: %v", err)
	}
}

func TestAnAccountKeepsOneChatPlanAndAPausedEditNeverRuns(t *testing.T) {
	t.Parallel()
	p := newPlanEnv(t)
	policy := p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep1)
	if err := p.save(t, policy); err != nil {
		t.Fatalf("save the plan: %v", err)
	}
	if _, err := p.settings.Save(p.admin, p.link, connectorsapi.ChatConversationHandlingRequest{
		Name: "second", Policy: policy, Enabled: true,
	}); !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("a second plan for one account: %v, want a conflict", err)
	}
	version := commonapi.RowVersion(*p.plan.Version)
	saved, err := p.settings.Save(p.admin, p.link, connectorsapi.ChatConversationHandlingRequest{
		Name: "paused", Policy: p.policy(commonapi.WebsiteInquiryModeOneColleague, p.e.Rep1, p.e.Rep2),
		AutomationId: &p.plan.Id, AutomationVersion: &version,
	})
	if err != nil {
		t.Fatalf("save the edit paused: %v", err)
	}
	if saved.Automation.Version == nil || *saved.Automation.Version != *p.plan.Version+1 || saved.Automation.Status != commonapi.AutomationStatusPaused {
		t.Fatalf("the paused edit took more than one write or stayed on: %+v", saved.Automation)
	}
	p.write(t, "930001")
	if c := p.conversation(t, "930001"); c.holder != nil {
		t.Fatalf("a paused plan handed out a conversation to %s", *c.holder)
	}
}
