// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A reply sent from Margince into a WhatsApp Business or Zalo OA chat. The real
// HTTP door, send job and the networks' own senders run against a fake of each
// network's send endpoint.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// networkSend is one message a network's send endpoint took.
type networkSend struct {
	path, credential string
	body             map[string]any
}

// networkSendAPI answers WhatsApp's and Zalo's send endpoints with the next
// message id, and records what each send carried.
type networkSendAPI struct {
	srv  *httptest.Server
	mu   sync.Mutex
	sent []networkSend
}

func newNetworkSendAPI(t *testing.T) *networkSendAPI {
	t.Helper()
	api := &networkSendAPI{}
	api.srv = httptest.NewServer(http.HandlerFunc(api.serve))
	t.Cleanup(api.srv.Close)
	return api
}

func (a *networkSendAPI) serve(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	raw, err := io.ReadAll(r.Body)
	var body map[string]any
	if err != nil || json.Unmarshal(raw, &body) != nil {
		http.Error(w, "unreadable", http.StatusBadRequest)
		return
	}
	credential := r.Header.Get("Authorization") + r.Header.Get("access_token")
	a.sent = append(a.sent, networkSend{path: r.URL.Path, credential: credential, body: body})
	id := "out-" + strconv.Itoa(len(a.sent))
	answer := map[string]any{"error": 0, "data": map[string]any{"message_id": id}}
	if strings.HasSuffix(r.URL.Path, "/messages") {
		answer = map[string]any{"messaging_product": "whatsapp", "messages": []map[string]any{{"id": id}}}
	}
	if err := json.NewEncoder(w).Encode(answer); err != nil {
		http.Error(w, "encode", http.StatusInternalServerError)
	}
}

func (a *networkSendAPI) messages() []networkSend {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]networkSend(nil), a.sent...)
}

// replyRegistry sends WhatsApp and Zalo replies through the networks' own
// senders, pointed at api.
func (c *telegramEnv) replyRegistry(api *networkSendAPI) *capture.Registry {
	senders := capture.NewChatSenders(c.DB(), c.vault, nil)
	senders.WhatsApp = whatsapp.NewSender(whatsapp.NewClient(api.srv.Client(), api.srv.URL, "v23.0", whatsapp.WithoutDialGuardForTest()))
	senders.Zalo = zalo.NewSender(zalo.NewClient(api.srv.Client(), "", api.srv.URL))
	return c.sendRegistry().WithChatSenders(senders)
}

// sendReply posts replyText as a reader's reply to the message and waits for its send job.
func (c *telegramEnv) sendReply(t *testing.T, anchor string, awaitSend func()) commonapi.Activity {
	t.Helper()
	var answer json.RawMessage
	if status := c.Call(t, http.MethodPost, "/v1/activities/"+anchor+"/send-message", integration.AnyMap{
		"body": replyText, "consent_purpose": "transactional",
	}, nil, &answer); status != http.StatusAccepted {
		t.Fatalf("a reader's reply into the business chat → %d %s, want 202", status, answer)
	}
	var sent commonapi.Activity
	if err := json.Unmarshal(answer, &sent); err != nil {
		t.Fatalf("decoding the staged reply: %v", err)
	}
	awaitSend()
	return sent
}

// firstNetworkSendID is the message id the stub network answers its first send with.
const firstNetworkSendID = "out-1"

// assertReplySent checks the delivery is sent under the provider's id, and
// that the reply task of the message it answers is done.
func (c *telegramEnv) assertReplySent(t *testing.T, sent commonapi.Activity, asked string) {
	t.Helper()
	if n := c.count(t, `SELECT count(*) FROM comms_outbound WHERE activity_id = $1 AND status = 'sent' AND provider_message_id = $2`,
		sent.Id, firstNetworkSendID); n != 1 {
		t.Errorf("%d sent deliveries carry the network's id %s, want 1", n, firstNetworkSendID)
	}
	if n := c.count(t, `SELECT count(*) FROM activity WHERE source_system = 'business_chat_reply'
		AND source_activity_id = $1 AND done_at IS NOT NULL`, asked); n != 1 {
		t.Errorf("%d done reply tasks on the answered message, want 1", n)
	}
}

func waInboundAt(phoneID, wamid, text string, at time.Time) string {
	return waChange("messages", phoneID, waAda, "messages",
		fmt.Sprintf(`{"from":"491701234567","id":%q,"timestamp":"%d","type":"text","text":{"body":%q}}`, wamid, at.Unix(), text))
}

// A reader's reply into a WhatsApp chat goes out from the number, through its
// own token, to the customer's wa_id. An app echo of it lands on the reply.
func TestAReadersReplyGoesOutFromTheWhatsAppNumber(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7101")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.Q1", "Do you deliver on Saturday?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	asked, _ := c.waFiled(t, "wamid.Q1")
	c.grantConsent(t, asked.contact, "transactional")

	if offer := c.businessReplyOffer(t, asked.id); offer == nil || offer.Refusal != nil || offer.AnchorId.String() != asked.id {
		t.Fatalf("a reader is offered %+v, want a reply on the message", offer)
	}
	sent := c.sendReply(t, asked.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })

	wire := api.messages()
	if len(wire) != 1 {
		t.Fatalf("transmitted %d messages, want one", len(wire))
	}
	text, _ := wire[0].body["text"].(map[string]any)
	if wire[0].path != "/v23.0/7101/messages" || wire[0].credential != "Bearer EAAG-7101" ||
		wire[0].body["to"] != "491701234567" || text["body"] != replyText {
		t.Fatalf("transmitted %+v, want a text from number 7101 to the customer", wire[0])
	}
	c.assertReplySent(t, sent, asked.id)

	c.deliverWA(t, n, waEcho(n.phoneID, "out-1", replyText))
	awaitWA(t, sub)
	if got := c.count(t, `SELECT count(*) FROM activity WHERE thread_key = $1 AND direction = 'outbound'`, asked.thread); got != 1 {
		t.Fatalf("%d outbound messages on the conversation after the echo, want 1", got)
	}
	if echo, ok := c.waFiled(t, "out-1"); !ok || echo.id != sent.Id.String() {
		t.Errorf("the echo is filed as %+v (%v), want the sent reply %s", echo, ok, sent.Id)
	}
}

// A reply Meta took and later reports failed reads as not delivered. The status
// names the number's link, while the reply was recorded under the number's seat.
func TestAWhatsAppReplyMetaReportsFailedReadsAsNotDelivered(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7105")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.F1", "Is the order on its way?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	asked, _ := c.waFiled(t, "wamid.F1")
	c.grantConsent(t, asked.contact, "transactional")
	sent := c.sendReply(t, asked.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })
	c.assertReplySent(t, sent, asked.id)

	failed := waChange("messages", n.phoneID, "", "statuses",
		`{"id":"out-1","status":"failed","timestamp":"1764000500","recipient_id":"491701234567","errors":[{"code":131026}]}`)
	if status := c.deliverWA(t, n, failed); status != http.StatusOK {
		t.Fatalf("the failed status answered %d, want 200", status)
	}
	if got := c.count(t, `SELECT count(*) FROM comms_outbound WHERE activity_id = $1 AND bounced_at IS NOT NULL`, sent.Id.String()); got != 1 {
		t.Fatalf("%d bounced deliveries for the reply after Meta reported it failed, want 1", got)
	}
	if n := c.count(t, `SELECT count(*) FROM activity WHERE source_system='business_chat_reply' AND source_activity_id=$1 AND NOT is_done`, asked.id); n != 1 {
		t.Fatalf("after a failed delivery got %d open reply tasks, want one", n)
	}
}

// Past a day since the customer last wrote, Meta takes no free-form message.
// Reply is offered disabled for that reason, and the send is refused unstaged.
func TestAWhatsAppReplyPastTheDayWindowIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7102")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.Q2", "question", clocktest.Now(t).Add(-25*time.Hour)))
	awaitWA(t, sub)
	filed, _ := c.waFiled(t, "wamid.Q2")
	c.grantConsent(t, filed.contact, "transactional")

	closed := commonapi.ActivityBusinessReplyRefusalWindowClosed
	if offer := c.businessReplyOffer(t, filed.id); offer == nil || offer.Refusal == nil || *offer.Refusal != closed {
		t.Errorf("the row offers %+v, want Reply disabled because the window closed", offer)
	}
	var refusal json.RawMessage
	status := c.Call(t, http.MethodPost, "/v1/activities/"+filed.id+"/send-message", integration.AnyMap{
		"body": "reply from the CRM", "consent_purpose": "transactional",
	}, nil, &refusal)
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(refusal), "business_reply_window_closed") {
		t.Errorf("the reply → %d %s, want 422 naming the closed window", status, refusal)
	}
	if got := c.count(t, `SELECT count(*) FROM activity WHERE direction = 'outbound' AND thread_key = $1`, filed.thread); got != 0 {
		t.Errorf("%d outbound activities staged on the thread, want none", got)
	}
	if sent := api.messages(); len(sent) != 0 {
		t.Errorf("%d messages reached Meta, want none", len(sent))
	}
}

// A reconnect archives the number's link and makes a new one. A message filed
// before it still takes a reply, which goes out through the live link.
func TestAMessageFromBeforeAReconnectIsRepliedToThroughTheLiveLink(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	first := c.connectNumber(t, "7103")
	c.deliverWA(t, first, waInboundAt(first.phoneID, "wamid.Q3", "Is it in stock?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	asked, _ := c.waFiled(t, "wamid.Q3")
	c.grantConsent(t, asked.contact, "transactional")
	c.disconnectConnection(t, "whatsapp", first.id)
	again := c.connectNumberFor(t, first.phoneID, first.team)

	if offer := c.businessReplyOffer(t, asked.id); offer == nil || offer.Refusal != nil {
		t.Fatalf("after the reconnect a reader is offered %+v, want a reply on the earlier message", offer)
	}
	sent := c.sendReply(t, asked.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })
	if wire := api.messages(); len(wire) != 1 || wire[0].path != "/v23.0/7103/messages" {
		t.Fatalf("transmitted %+v, want one message from number 7103", wire)
	}
	c.assertReplySent(t, sent, asked.id)
	if n := c.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND business_chat_link_id = $2`, sent.Id, again.id); n != 1 {
		t.Errorf("the reply names the live link in %d rows, want 1", n)
	}
}

// The last check before the wire asks whether the account is still connected,
// so a disconnect after the resolve keeps the reply off the wire.
func TestTheRecheckBeforeTheWireRefusesADisconnectedNumber(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	registry := c.replyRegistry(api)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: registry})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7104")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.Q4", "Can I pick it up?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	asked, _ := c.waFiled(t, "wamid.Q4")
	c.grantConsent(t, asked.contact, "transactional")
	sent := c.sendReply(t, asked.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })

	var user, seat ids.UUID
	if err := apptest.InWorkspace(c.AppEnv, t, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `SELECT user_id, connection_id FROM comms_outbound WHERE activity_id = $1`, sent.Id).Scan(&user, &seat)
	}); err != nil {
		t.Fatalf("reading the reply's sender and account: %v", err)
	}
	recheck := func() error {
		return registry.RecheckBusinessReply(t.Context(), ids.From[ids.UserKind](user), whatsapp.Provider, seat,
			ids.From[ids.ActivityKind](ids.MustParse(sent.Id.String())))
	}
	if err := recheck(); err != nil {
		t.Fatalf("the recheck of a live number → %v, want nil", err)
	}
	c.disconnectConnection(t, "whatsapp", n.id)
	if err := recheck(); !errors.Is(err, capture.ErrNoConnection) {
		t.Errorf("the recheck after a disconnect → %v, want ErrNoConnection", err)
	}
}

func zaloInboundAt(oaID, msgID, text string, at time.Time) (body, timestamp string) {
	timestamp = strconv.FormatInt(at.UnixMilli(), 10)
	return fmt.Sprintf(`{"app_id":%q,"event_name":"user_send_text","timestamp":%q,"sender":{"id":%q},"recipient":{"id":%q},"message":{"msg_id":%q,"text":%q}}`,
		zaloAppID, timestamp, zaloCustomer, oaID, msgID, text), timestamp
}

// A Zalo OA takes a reply for two days after the customer wrote. The reply
// goes out as a consultation message through the OA's token, and Zalo's
// oa_send_text event of it lands on the reply.
func TestAReadersReplyGoesOutFromTheZaloOAWithinTwoDays(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	oa := c.connectOA(t, "4318826401")
	wrote := clocktest.Now(t).Add(-30 * time.Hour).Truncate(time.Millisecond)
	body, timestamp := zaloInboundAt(oa.oaID, "zq-1", "Còn hàng không?", wrote)
	c.deliverZaloAt(t, oa, body, timestamp)
	awaitZalo(t, sub)
	asked, _ := c.zaloFiled(t, "zq-1")
	c.grantConsent(t, asked.contact, "transactional")

	offer := c.businessReplyOffer(t, asked.id)
	if offer == nil || offer.Refusal != nil || offer.WindowClosesAt == nil || !offer.WindowClosesAt.Equal(wrote.Add(48*time.Hour)) {
		t.Fatalf("a reader is offered %+v, want a reply open until two days after the customer wrote", offer)
	}
	sent := c.sendReply(t, asked.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })

	wire := api.messages()
	if len(wire) != 1 {
		t.Fatalf("transmitted %d messages, want one", len(wire))
	}
	recipient, _ := wire[0].body["recipient"].(map[string]any)
	message, _ := wire[0].body["message"].(map[string]any)
	if wire[0].path != "/v3.0/oa/message/cs" || wire[0].credential != c.zaloGrants.Issued(oa.oaID) ||
		recipient["user_id"] != zaloCustomer || message["text"] != replyText {
		t.Fatalf("transmitted %+v, want a consultation message from the OA to the customer", wire[0])
	}
	c.assertReplySent(t, sent, asked.id)

	c.deliverZalo(t, oa, zaloOutbound(oa.oaID, "out-1", replyText))
	awaitZalo(t, sub)
	if got := c.count(t, `SELECT count(*) FROM activity WHERE thread_key = $1 AND direction = 'outbound'`, asked.thread); got != 1 {
		t.Fatalf("%d outbound messages on the conversation after Zalo's copy, want 1", got)
	}
	if echo, ok := c.zaloFiled(t, "out-1"); !ok || echo.id != sent.Id.String() {
		t.Errorf("Zalo's copy is filed as %+v (%v), want the sent reply %s", echo, ok, sent.Id)
	}
}

// A customer who wrote by BSUID, then by phone, has two threads. The later
// message opens the window on both, so the older thread takes a reply too.
func TestABSUIDThreadTakesAReplyWhileTheCustomerWritesByPhone(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7106")
	c.deliverWA(t, n, waChange("messages", n.phoneID, `{"profile":{"name":"Cy"},"user_id":"US.88"}`, "messages",
		fmt.Sprintf(`{"from_user_id":"US.88","id":"wamid.Y1","timestamp":"%d","type":"text","text":{"body":"first"}}`, clocktest.Now(t).Add(-30*time.Hour).Unix())))
	awaitWA(t, sub)
	c.deliverWA(t, n, waChange("messages", n.phoneID, `{"profile":{"name":"Cy"},"wa_id":"491709990003","user_id":"US.88"}`, "messages",
		fmt.Sprintf(`{"from":"491709990003","from_user_id":"US.88","id":"wamid.Y2","timestamp":"%d","type":"text","text":{"body":"again"}}`, clocktest.Now(t).Add(-time.Hour).Unix())))
	awaitWA(t, sub)
	older, _ := c.waFiled(t, "wamid.Y1")
	newer, _ := c.waFiled(t, "wamid.Y2")
	if older.thread == newer.thread {
		t.Fatalf("both messages filed on thread %s, want a BSUID thread and a phone thread", older.thread)
	}
	c.grantConsent(t, older.contact, "transactional")

	if offer := c.businessReplyOffer(t, older.id); offer == nil || offer.Refusal != nil {
		t.Fatalf("the BSUID thread offers %+v, want a reply while the phone thread's window is open", offer)
	}
	sent := c.sendReply(t, older.id, func() { awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind()) })
	if wire := api.messages(); len(wire) != 1 || wire[0].path != "/v23.0/7106/messages" {
		t.Fatalf("transmitted %+v, want one message from number 7106", wire)
	}
	// The customer's one reply task follows their latest message; the reply settles it.
	c.assertReplySent(t, sent, newer.id)
}

// The phone thread is linked to the BSUID thread by its one message that
// carried both keys; its later phone-only message still opens the window.
func TestALaterPhoneOnlyMessageOpensTheWindowOnTheLinkedBSUIDThread(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7109")
	at := func(ago time.Duration) int64 { return clocktest.Now(t).Add(-ago).Unix() }
	c.deliverWA(t, n, waChange("messages", n.phoneID, `{"profile":{"name":"Ev"},"user_id":"US.89"}`, "messages",
		fmt.Sprintf(`{"from_user_id":"US.89","id":"wamid.L1","timestamp":"%d","type":"text","text":{"body":"first"}}`, at(40*time.Hour))))
	awaitWA(t, sub)
	c.deliverWA(t, n, waChange("messages", n.phoneID, `{"profile":{"name":"Ev"},"wa_id":"491709990005","user_id":"US.89"}`, "messages",
		fmt.Sprintf(`{"from":"491709990005","from_user_id":"US.89","id":"wamid.L2","timestamp":"%d","type":"text","text":{"body":"both"}}`, at(30*time.Hour))))
	awaitWA(t, sub)
	c.deliverWA(t, n, waChange("messages", n.phoneID, `{"profile":{"name":"Ev"},"wa_id":"491709990005"}`, "messages",
		fmt.Sprintf(`{"from":"491709990005","id":"wamid.L3","timestamp":"%d","type":"text","text":{"body":"phone"}}`, at(time.Hour))))
	awaitWA(t, sub)
	bsuid, _ := c.waFiled(t, "wamid.L1")
	phoneOnly, _ := c.waFiled(t, "wamid.L3")
	if bsuid.thread == phoneOnly.thread {
		t.Fatalf("both messages filed on thread %s, want a BSUID thread and a phone thread", bsuid.thread)
	}
	c.grantConsent(t, bsuid.contact, "transactional")

	if offer := c.businessReplyOffer(t, bsuid.id); offer == nil || offer.Refusal != nil {
		t.Errorf("the BSUID thread offers %+v, want a reply: the phone thread's latest message is an hour old", offer)
	}
}

// A phone key is the same under every number, but a message to another number
// opens no window here.
func TestAPhoneMessageToAnotherNumberLeavesTheWindowClosed(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	here, there := c.connectNumber(t, "7107"), c.connectNumber(t, "7108")
	phone := func(n waNumber, wamid string, at time.Time) string {
		return waChange("messages", n.phoneID, `{"profile":{"name":"Di"},"wa_id":"491709990004"}`, "messages",
			fmt.Sprintf(`{"from":"491709990004","id":%q,"timestamp":"%d","type":"text","text":{"body":"hello"}}`, wamid, at.Unix()))
	}
	c.deliverWA(t, here, phone(here, "wamid.Z1", clocktest.Now(t).Add(-30*time.Hour)))
	awaitWA(t, sub)
	c.deliverWA(t, there, phone(there, "wamid.Z2", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	filed, _ := c.waFiled(t, "wamid.Z1")
	c.grantConsent(t, filed.contact, "transactional")

	closed := commonapi.ActivityBusinessReplyRefusalWindowClosed
	if offer := c.businessReplyOffer(t, filed.id); offer == nil || offer.Refusal == nil || *offer.Refusal != closed {
		t.Errorf("number 7107 offers %+v, want Reply disabled: the customer wrote to 7108 only", offer)
	}
}

func TestAChatReplyLeavesCompetingTasksOpen(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7112")
	// Separate questions by phone and business ID precede the first proof
	// that both identifiers belong to one contact.
	for _, delivery := range []string{
		waInboundAt(n.phoneID, "wamid.P1", "Does it ship today?", time.Unix(1764000100, 0)),
		waChange("messages", n.phoneID, `{"profile":{"name":"Ada"},"user_id":"US.10"}`, "messages",
			`{"from_user_id":"US.10","id":"wamid.P2","timestamp":"1764000200","type":"text","text":{"body":"Is there a warranty?"}}`),
		waChange("messages", n.phoneID, `{"profile":{"name":"Ada"},"wa_id":"491701234567","user_id":"US.10"}`, "messages",
			`{"from":"491701234567","from_user_id":"US.10","id":"wamid.P3","timestamp":"1764000300","type":"text","text":{"body":"Hello?"}}`),
		waEcho(n.phoneID, "wamid.P4", "Yes."),
	} {
		c.deliverWA(t, n, delivery)
		awaitWA(t, sub)
	}
	if _, found := c.waFiled(t, "wamid.P4"); !found {
		t.Fatal("missing provider reply")
	}
	if got := c.count(t, `SELECT count(*) FROM activity WHERE source_system='business_chat_reply' AND NOT is_done`); got != 2 {
		t.Fatalf("ambiguous reply left %d tasks open, want two", got)
	}
}
