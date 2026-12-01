// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The Deal Room buyer edge, end to end through the real stack: a rep opens a
// room, publishes it, invites a buyer; the buyer exchanges the link, reads the
// release, ticks a to-do; the rep pauses and then revokes; the buyer's session
// stops answering. Alongside, the two security properties the edge exists for:
// every dead credential reads alike, and a room session holds no CRM authority.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/blobstore"
)

// buyerRoom is the seller-side setup every scenario starts from: a live,
// published room with one invited buyer, and the buyer's credential.
type buyerRoom struct {
	roomID     string
	dealID     string
	credential string
	email      string
	// queued is what the invitation said about its own mail: whether it was
	// handed to the sender, never that a mailbox received it. Carried here so the suite
	// asserting that distinction shares this helper rather than growing a
	// second copy of the same three requests.
	queued bool
}

// openRoomWithABuyer creates a room and invites one buyer into it. There is no
// publish step: a room is live from creation, and the invitation is the gate.
func openRoomWithABuyer(t *testing.T, e *apptest.AppEnv) buyerRoom {
	t.Helper()
	stages := apptest.DiscoverSeededPipeline(t, e)
	dealID := apptest.CreateOpenDeal(t, e, stages)

	var room AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealID, "title": "Acme rollout", "welcome_message": "Welcome, Laura.", "source": "manual",
	}, nil, &room); status != http.StatusCreated {
		t.Fatalf("create room = %d %v", status, room)
	}
	roomID, _ := room["id"].(string)

	var issued AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+roomID+"/participants", AnyMap{
		"full_name": "Laura Buyer", "email": "laura@buyer.example", "capability": "comment", "source": "manual",
	}, nil, &issued); status != http.StatusCreated {
		t.Fatalf("invite = %d %v", status, issued)
	}
	credential, _ := issued["credential"].(string)
	if credential == "" {
		t.Fatalf("invite returned no credential: %v", issued)
	}
	// Asserted rather than defaulted: `queued` is a required response property.
	// Reading a missing one as false would pass the test that expects false.
	queued, present := issued["queued"].(bool)
	if !present {
		t.Fatalf("the issued invitation carries no boolean `queued`, so nothing says whether the "+
			"seller must pass the link on by hand: %v", issued)
	}
	return buyerRoom{roomID: roomID, dealID: dealID, credential: credential, email: "laura@buyer.example", queued: queued}
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestABuyerEntersTheRoomReadsTheReleaseAndSpeaks(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	assertRoomWriteShape(t, e, room.roomID, "deal_room.opened", "create", "deal_room")
	assertRoomWriteShape(t, e, room.roomID, "deal_room.participant_invited", "invite", "deal_room_participant")

	var peek AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/peek", AnyMap{"credential": room.credential}, nil, &peek); status != http.StatusOK || peek["exchangeable"] != true {
		t.Fatalf("peek = %d %v, want 200 exchangeable", status, peek)
	}

	var session AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &session); status != http.StatusOK {
		t.Fatalf("exchange = %d %v", status, session)
	}
	token, _ := session["session_token"].(string)

	// One-time: the same credential a second time admits nobody.
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, nil); status != http.StatusNotFound {
		t.Fatalf("second exchange = %d, want 404", status)
	}

	var me AnyMap
	if status := publicCall(t, e, "GET", "/v1/public/rooms/me", nil, bearer(token), &me); status != http.StatusOK {
		t.Fatalf("me = %d %v", status, me)
	}
	if me["access"] != "live" {
		t.Fatalf("access = %v, want live", me["access"])
	}
	content, _ := me["room"].(map[string]any)
	if content["title"] != "Acme rollout" || content["welcome_message"] != "Welcome, Laura." {
		t.Fatalf("room content = %v", content)
	}
	participant, _ := me["participant"].(map[string]any)
	if participant["email"] != room.email {
		t.Fatalf("participant = %v", participant)
	}

	// The room IS what the buyer reads: a rename reaches them on their next
	// read, with no second act by the seller.
	var patched AnyMap
	if status := e.Call(t, "PATCH", "/v1/deal-rooms/"+room.roomID, AnyMap{"title": "Renamed live"}, nil, &patched); status != http.StatusOK {
		t.Fatalf("patch = %d %v", status, patched)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.updated", "update", "deal_room")
	if status := publicCall(t, e, "GET", "/v1/public/rooms/me", nil, bearer(token), &me); status != http.StatusOK {
		t.Fatalf("me after rename = %d", status)
	}
	if content, _ := me["room"].(map[string]any); content["title"] != "Renamed live" {
		t.Fatalf("the rename did not reach the buyer: %v", content["title"])
	}

	// The buyer speaks: a room-level thread.
	var opened AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{"body": "When does the pilot start?"}, bearer(token), &opened); status != http.StatusCreated {
		t.Fatalf("open thread = %d %v", status, opened)
	}

	// The seller reads the same thread, attributed to the buyer's side.
	var sellerThreads AnyMap
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID+"/threads", nil, nil, &sellerThreads); status != http.StatusOK {
		t.Fatalf("seller threads = %d", status)
	}
	sellerList, _ := sellerThreads["data"].([]any)
	if len(sellerList) != 1 {
		t.Fatalf("seller threads = %v, want the one the buyer opened", sellerList)
	}
	first, _ := sellerList[0].(map[string]any)
	comments, _ := first["comments"].([]any)
	firstComment, _ := comments[0].(map[string]any)
	author, _ := firstComment["author"].(map[string]any)
	if author["side"] != "buyer" {
		t.Fatalf("seller view of the buyer's comment = %v", first)
	}

	// Pause: the session still resolves, content is withheld, the tick refuses.
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/pause", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("pause = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.paused", "pause", "deal_room")
	// A fresh map: decoding into the one above would keep its old "room" key.
	var paused AnyMap
	if status := publicCall(t, e, "GET", "/v1/public/rooms/me", nil, bearer(token), &paused); status != http.StatusOK || paused["access"] != "paused" || paused["room"] != nil {
		t.Fatalf("paused me = %d %v, want access paused and no room", status, paused)
	}
	var refused AnyMap
	// 409, not 422: nothing is wrong with what the buyer sent. The room's state
	// conflicts with the write, and only the seller can clear it — which is a
	// different thing to tell a client than "we could not process your input"
	// (#2269).
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{"body": "still there?"}, bearer(token), &refused); status != http.StatusConflict || refused["code"] != "deal_room_paused" {
		t.Fatalf("comment while paused = %d %v, want 409 deal_room_paused", status, refused)
	}

	// Revoke: the next request is refused.
	var roster AnyMap
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID+"/participants", nil, nil, &roster); status != http.StatusOK {
		t.Fatalf("roster = %d", status)
	}
	seats, _ := roster["data"].([]any)
	seat, _ := seats[0].(map[string]any)
	participantID, _ := seat["id"].(string)
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/participants/"+participantID+"/revoke", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("revoke = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.participant_revoked", "revoke", "deal_room_participant")
	if status := publicCall(t, e, "GET", "/v1/public/rooms/me", nil, bearer(token), nil); status != http.StatusUnauthorized {
		t.Fatalf("me after revoke = %d, want 401", status)
	}
}

// Resuming, handing a seat a new link, closing and archiving each change a row.
// That row, its audit row and the room's event commit in one transaction.
func TestEachRoomLifecycleWriteCommitsItsAuditAndItsEventTogether(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	path := "/v1/deal-rooms/" + room.roomID

	if status := e.Call(t, "POST", path+"/pause", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("pause = %d", status)
	}
	if status := e.Call(t, "POST", path+"/resume", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("resume = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.resumed", "resume", "deal_room")

	// The buyer's ask for a link is what the resend answers on the seat's own
	// row, so that row is one the resend writes.
	if status := publicCall(t, e, "POST", "/v1/public/rooms/link-request",
		AnyMap{"email": room.email}, nil, nil); status != http.StatusAccepted {
		t.Fatalf("link request = %d, want 202", status)
	}
	if status := e.Call(t, "POST", path+"/participants/"+participantOf(t, e, room)+"/resend",
		AnyMap{}, nil, nil); status != http.StatusCreated {
		t.Fatalf("resend = %d, want 201", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.participant_credential_reissued", "invite", "deal_room_participant")

	if status := e.Call(t, "POST", path+"/close", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("close = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.closed", "close", "deal_room")

	if status := e.Call(t, "DELETE", path, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("archive = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.archived", "archive", "deal_room")
}

// assertRoomWriteShape reads the room's newest event of one type, the audit row
// its trace names and the row that audit row records. One transaction wrote all
// three. A room's events follow the room, while the audit row records the room,
// the seat or the thread the act changed.
func assertRoomWriteShape(t *testing.T, e *apptest.AppEnv, roomID, eventType, action, auditedType string) {
	t.Helper()
	var rowXact, auditXact, eventXact, auditAction, auditType string
	if err := e.Owner.QueryRow(context.Background(), `
		SELECT COALESCE((SELECT xmin::text FROM deal_room WHERE id = a.entity_id),
		                (SELECT xmin::text FROM deal_room_participant WHERE id = a.entity_id),
		                (SELECT xmin::text FROM deal_room_thread WHERE id = a.entity_id), 'no row'),
		       a.xmin::text, a.action, a.entity_type, o.xmin::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		 WHERE o.envelope->>'type' = $1 AND o.envelope #>> '{entity,id}' = $2
		 ORDER BY o.seq DESC LIMIT 1`, eventType, roomID).Scan(
		&rowXact, &auditXact, &auditAction, &auditType, &eventXact); err != nil {
		t.Fatalf("reading the room's %s event with its audit row: %v", eventType, err)
	}
	if auditAction != action || auditType != auditedType {
		t.Errorf("the audit row beside %s records %q on a %s, want %q on a %s",
			eventType, auditAction, auditType, action, auditedType)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the changed row, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}

func TestEveryDeadCredentialReadsAlikeAndARoomSessionHoldsNoCRMAuthority(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)

	// Pause BEFORE the exchange: a valid credential for a paused room still
	// exchanges, so the anonymous edge cannot say whether a room is paused.
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/pause", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("pause = %d", status)
	}
	var session AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &session); status != http.StatusOK {
		t.Fatalf("exchange into a paused room = %d, want 200", status)
	}
	token, _ := session["session_token"].(string)

	// Unknown, consumed and a session token presented as a credential: one answer.
	var shapes []AnyMap
	for _, dead := range []string{"mdr_unknown", room.credential, token} {
		var body AnyMap
		status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": dead}, nil, &body)
		if status != http.StatusNotFound {
			t.Fatalf("exchange %q = %d, want 404", dead, status)
		}
		delete(body, "instance")
		shapes = append(shapes, body)
		var peek AnyMap
		if status := publicCall(t, e, "POST", "/v1/public/rooms/peek", AnyMap{"credential": dead}, nil, &peek); status != http.StatusOK || peek["exchangeable"] != false {
			t.Fatalf("peek %q = %d %v, want 200 not exchangeable", dead, status, peek)
		}
	}
	for i := 1; i < len(shapes); i++ {
		if len(shapes[i]) != len(shapes[0]) || shapes[i]["code"] != shapes[0]["code"] || shapes[i]["detail"] != shapes[0]["detail"] {
			t.Fatalf("dead credentials read differently: %v vs %v", shapes[0], shapes[i])
		}
	}

	// The room session is not a passport: every seat route refuses it.
	for _, path := range []string{"/v1/deals", "/v1/contacts", "/v1/companies", "/v1/deal-rooms", "/v1/me"} {
		if status := publicCall(t, e, "GET", path, nil, bearer(token), nil); status != http.StatusUnauthorized {
			t.Fatalf("GET %s with a room session = %d, want 401", path, status)
		}
	}

	// A read-only participant reads the list but cannot work it.
	var viewerIssued AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/participants", AnyMap{
		"full_name": "Victor Viewer", "email": "victor@buyer.example", "capability": "view", "source": "manual",
	}, nil, &viewerIssued); status != http.StatusCreated {
		t.Fatalf("invite viewer = %d %v", status, viewerIssued)
	}
	var viewerSession AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": viewerIssued["credential"]}, nil, &viewerSession); status != http.StatusOK {
		t.Fatalf("viewer exchange = %d", status)
	}
	viewerToken, _ := viewerSession["session_token"].(string)
	var viewerRefused AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{"body": "hello"}, bearer(viewerToken), &viewerRefused); status != http.StatusUnprocessableEntity || !strings.Contains(fmt.Sprint(viewerRefused["detail"]), "read-only") {
		t.Fatalf("viewer comment = %d %v, want 422 view_only", status, viewerRefused)
	}

	// Sign-out works while paused (an access act), and ends the session.
	if status := publicCall(t, e, "POST", "/v1/public/rooms/sign-out", nil, bearer(token), nil); status != http.StatusNoContent {
		t.Fatalf("sign-out = %d, want 204", status)
	}
	if status := publicCall(t, e, "GET", "/v1/public/rooms/me", nil, bearer(token), nil); status != http.StatusUnauthorized {
		t.Fatalf("me after sign-out = %d, want 401", status)
	}
}

// uploadDealFile files a document on the deal over the real upload route, the
// way a rep does, and returns the attachment id.
func uploadDealFile(t *testing.T, e *apptest.AppEnv, dealID, filename string, data []byte) string {
	t.Helper()
	body, ctype := apptest.MultipartAttachment(t, "deal", dealID, filename, data)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.TS.URL+"/v1/attachments", body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", ctype)
	resp, err := e.Client.Do(req) //nolint:bodyclose // closed by apptest.CloseBody below
	if err != nil {
		t.Fatal(err)
	}
	defer apptest.CloseBody(t, resp)
	var att AnyMap
	if err := json.NewDecoder(resp.Body).Decode(&att); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload = %d (%v) %v", resp.StatusCode, err, att)
	}
	id, _ := att["id"].(string)
	return id
}

// Revoking a seat kills the invitation that seat has not spent yet — twice
// over, and the two halves are separate defences that fail for different
// reasons.
//
// `revokeTx` ends access three ways at once, and one of them retires the
// outstanding invitation. That is the half a reader would expect, and nothing
// covered it at this door: the sibling case above revokes a seat holding a live
// SESSION, which is a different arm of the same function.
//
// The exchange ALSO joins the participant and requires `revoked_at IS NULL`.
// That is the half that matters when the first one did not happen — a
// participant revoked without its invitation being retired, which is the race
// the participant row lock exists to prevent. The invitation table carries no
// participant-state column, so without the join every check on the invitation
// row would read green for a contact the seller had already removed, and the
// buyer would enter a room they were taken out of.
//
// The first assertion holds the OUTCOME rather than either mechanism: through
// the endpoint both defences are in play, and removing either one alone leaves
// the credential just as dead — which is what defence in depth means and why
// the outcome is the honest thing to assert there.
//
// The second isolates the join, the only way it can be isolated: leave the
// invitation live and revoke the participant row alone. Removing
// `p.revoked_at IS NULL` turns that case into a 200 — a buyer entering a room
// they were taken out of — and nothing else in the statement notices.
func TestARevokedSeatCannotSpendTheInvitationItStillHolds(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)

	var roster AnyMap
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID+"/participants", nil, nil, &roster); status != http.StatusOK {
		t.Fatalf("roster = %d", status)
	}
	seats, _ := roster["data"].([]any)
	if len(seats) != 1 {
		t.Fatalf("the room lists %d seats, want the one buyer — the revoke below would otherwise name somebody else", len(seats))
	}
	seat, _ := seats[0].(map[string]any)
	participantID, _ := seat["id"].(string)

	// Revoked BEFORE the credential is ever spent, which is the whole case: the
	// invitation is untouched — not consumed, not superseded, not expired — so
	// only the participant join can refuse it.
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/participants/"+participantID+"/revoke", AnyMap{}, nil, nil); status != http.StatusOK {
		t.Fatalf("revoke = %d", status)
	}

	var body AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &body); status != http.StatusNotFound {
		t.Fatalf("exchange on a revoked seat's unspent credential = %d, want 404 — the buyer would enter a room they were taken out of", status)
	}

	// And the peek agrees, so a caller cannot learn from the two answers
	// disagreeing that the credential was real and the seat was revoked.
	var peek AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/peek", AnyMap{"credential": room.credential}, nil, &peek); status != http.StatusOK || peek["exchangeable"] != false {
		t.Fatalf("peek on a revoked seat's credential = %d %v, want 200 with exchangeable=false", status, peek)
	}

	// THE SECOND DEFENCE, with the first one taken away. A fresh seat, revoked
	// by writing the participant row alone so its invitation stays live — the
	// state a lost race would leave behind. Every check the invitation carries
	// still passes; only the join refuses it.
	second := inviteAnotherBuyer(t, e, room.roomID, "mira@buyer.example")
	revokeParticipantRowOnly(t, e, second.participantID)
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": second.credential}, nil, nil); status != http.StatusNotFound {
		t.Fatalf("exchange on a revoked participant whose invitation was NOT retired = %d, want 404 — "+
			"the invitation row alone cannot know the seat is gone, so the participant join is the only thing refusing it", status)
	}
}

// invitedSeat is one buyer's seat and the credential issued with it.
type invitedSeat struct {
	participantID string
	credential    string
}

func inviteAnotherBuyer(t *testing.T, e *apptest.AppEnv, roomID, email string) invitedSeat {
	t.Helper()
	var issued AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+roomID+"/participants", AnyMap{
		"full_name": "Mira Buyer", "email": email, "capability": "comment", "source": "manual",
	}, nil, &issued); status != http.StatusCreated {
		t.Fatalf("invite = %d %v", status, issued)
	}
	// The seat is NESTED: the response carries the credential at the top level
	// and the participant beside it.
	participant, _ := issued["participant"].(map[string]any)
	id, _ := participant["id"].(string)
	credential, _ := issued["credential"].(string)
	if id == "" || credential == "" {
		t.Fatalf("the issued invitation names no seat or no credential: %v", issued)
	}
	return invitedSeat{participantID: id, credential: credential}
}

// revokeParticipantRowOnly writes the one column the revoke writer writes
// FIRST, and none of the others.
//
// Deliberately not the endpoint: revokeTx retires the invitation in the same
// transaction, which is the defence this is trying to stand behind. Reaching
// past it is the only way to observe the guard that exists for when it does not
// land.
func revokeParticipantRowOnly(t *testing.T, e *apptest.AppEnv, participantID string) {
	t.Helper()
	ctx := context.Background()
	if err := e.DB().Pool().QueryRow(ctx,
		`UPDATE deal_room_participant SET revoked_at = now() WHERE id = $1 RETURNING id`,
		participantID).Scan(&participantID); err != nil {
		t.Fatalf("revoking the participant row: %v", err)
	}
}

func TestABuyerReadsAndDownloadsOnlyWhatTheReleaseNames(t *testing.T) {
	t.Parallel()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blobstore.NewMemory()))
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	var roomRow AnyMap
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID, nil, nil, &roomRow); status != http.StatusOK {
		t.Fatalf("room = %d", status)
	}
	dealID, _ := roomRow["deal_id"].(string)

	// A file on the deal goes into the room under a fixed group; one on some
	// other record is refused as absent.
	attachmentID := uploadDealFile(t, e, dealID, "DPA_v7.pdf", []byte("%PDF-DPA"))
	var doc AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/documents", AnyMap{
		"attachment_id": attachmentID, "group_key": "legal", "title": "Data processing agreement", "source": "manual",
	}, nil, &doc); status != http.StatusCreated {
		t.Fatalf("add document = %d %v", status, doc)
	}
	docID, _ := doc["id"].(string)
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/documents", AnyMap{
		"attachment_id": attachmentID, "group_key": "marketing", "source": "manual",
	}, nil, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown group = %d, want 422", status)
	}

	var session AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &session); status != http.StatusOK {
		t.Fatalf("exchange = %d", status)
	}
	token, _ := session["session_token"].(string)

	// A document added to the room is shared: no second act by the seller.
	var after AnyMap
	if status := publicCall(t, e, "GET", "/v1/public/rooms/documents", nil, bearer(token), &after); status != http.StatusOK {
		t.Fatalf("documents = %d", status)
	}
	list, _ := after["data"].([]any)
	if len(list) != 1 {
		t.Fatalf("the added document did not reach the buyer: %v", list)
	}
	first, _ := list[0].(map[string]any)
	if first["title"] != "Data processing agreement" || first["group_key"] != "legal" || first["filename"] != "DPA_v7.pdf" {
		t.Fatalf("document = %v", first)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, e.TS.URL+"/v1/public/rooms/documents/"+docID+"/file", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := e.TS.Client().Do(req) //nolint:bodyclose // closed by apptest.CloseBody below
	if err != nil {
		t.Fatal(err)
	}
	defer apptest.CloseBody(t, resp)
	bytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(bytes) != "%PDF-DPA" || !strings.Contains(resp.Header.Get("Content-Disposition"), "DPA_v7.pdf") {
		t.Fatalf("download = %d %q %q", resp.StatusCode, bytes, resp.Header.Get("Content-Disposition"))
	}

	// The file archived on the deal: the room entry survives for the seller to
	// remove, but the bytes are no longer the deal's to hand out.
	if status := e.Call(t, "DELETE", "/v1/attachments/"+attachmentID, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("archive attachment = %d", status)
	}
	if status := publicCall(t, e, "GET", "/v1/public/rooms/documents/"+docID+"/file", nil, bearer(token), nil); status != http.StatusNotFound {
		t.Fatalf("download of an archived file = %d, want 404", status)
	}

	// Removed from the room: gone for the buyer on their next read.
	if status := e.Call(t, "DELETE", "/v1/deal-rooms/"+room.roomID+"/documents/"+docID, nil, map[string]string{"If-Match": fmt.Sprint(doc["version"])}, nil); status != http.StatusOK {
		t.Fatalf("remove = %d", status)
	}
	var gone AnyMap
	publicCall(t, e, "GET", "/v1/public/rooms/documents", nil, bearer(token), &gone)
	if list, _ := gone["data"].([]any); len(list) != 0 {
		t.Fatalf("a removed document still reaches the buyer: %v", list)
	}
}

func TestTheConversationFlowsBothWaysAndADocumentIsNeverConfirmed(t *testing.T) {
	t.Parallel()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blobstore.NewMemory()))
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	var roomRow AnyMap
	e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID, nil, nil, &roomRow)
	dealID, _ := roomRow["deal_id"].(string)
	attachmentID := uploadDealFile(t, e, dealID, "MSA_v2.pdf", []byte("%PDF-MSA"))
	var doc AnyMap
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/documents", AnyMap{
		"attachment_id": attachmentID, "group_key": "legal", "source": "manual",
	}, nil, &doc)
	docID, _ := doc["id"].(string)

	// Two buyers on the same room, both able to speak in it.
	var session AnyMap
	publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &session)
	laura, _ := session["session_token"].(string)
	var ritaIssued, ritaSession AnyMap
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/participants", AnyMap{
		"full_name": "Rita Buyer", "email": "rita@buyer.example", "capability": "comment", "source": "manual",
	}, nil, &ritaIssued)
	publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": ritaIssued["credential"]}, nil, &ritaSession)
	rita, _ := ritaSession["session_token"].(string)

	// The seller asks on the document; the buyer answers; both names show.
	var opened AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/threads", AnyMap{
		"document_id": docID, "body": "Does clause 4 work for you?", "source": "manual",
	}, nil, &opened); status != http.StatusCreated {
		t.Fatalf("open thread = %d %v", status, opened)
	}
	threadID, _ := opened["id"].(string)
	var replied AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads/"+threadID+"/comments", AnyMap{"body": "Thirty days would."}, bearer(laura), &replied); status != http.StatusCreated {
		t.Fatalf("buyer reply = %d %v", status, replied)
	}
	comments, _ := replied["comments"].([]any)
	if len(comments) != 2 {
		t.Fatalf("comments = %v, want two", comments)
	}
	second, _ := comments[1].(map[string]any)
	author, _ := second["author"].(map[string]any)
	if author["side"] != "buyer" || author["name"] != "Laura Buyer" {
		t.Fatalf("reply author = %v", author)
	}

	// A required-change thread is still how a buyer says a document needs work.
	var required AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{
		"document_id": docID, "body": "Please shorten the cure period.", "required_change": true,
	}, bearer(rita), &required); status != http.StatusCreated {
		t.Fatalf("required-change thread = %d %v", status, required)
	}

	// Formally accepting a document is not something the room offers: sharing a
	// document is sharing it. The route is gone rather than refusing, so a buyer
	// holding a live credential has nothing to reach.
	for _, seat := range []struct {
		who   string
		token string
	}{
		{"Rita", rita},
		{"Laura", laura},
	} {
		status := publicCall(t, e, "POST", "/v1/public/rooms/documents/"+docID+"/decision",
			AnyMap{"kind": "confirm_version"}, bearer(seat.token), nil)
		if status != http.StatusNotFound {
			t.Fatalf("%s deciding on a document = %d, want 404: the route is retired", seat.who, status)
		}
	}

	requiredID, _ := required["id"].(string)
	if status := e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/threads/"+requiredID+"/resolve", nil, nil, nil); status != http.StatusOK {
		t.Fatalf("resolve = %d", status)
	}
	assertRoomWriteShape(t, e, room.roomID, "deal_room.thread_resolved", "resolve", "deal_room_thread")
	// A resolved thread takes no more replies — a conflict with the thread's
	// state rather than a fault in the reply, and answered as one.
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads/"+requiredID+"/comments", AnyMap{"body": "one more"}, bearer(rita), nil); status != http.StatusConflict {
		t.Fatalf("reply on resolved = %d, want 409", status)
	}

	// The seller has no decisions read either: the whole surface went with the
	// feature rather than lingering as an endpoint that always answers empty.
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID+"/decisions", nil, nil, nil); status != http.StatusNotFound {
		t.Fatalf("seller decisions read = %d, want 404: the route is retired", status)
	}

	// A thread follows its document out of the room. Removing the document is
	// how a seller takes something back — and the conversation about it goes
	// with it, rather than hanging in the buyer's list pointing at nothing.
	withdrawn := uploadDealFile(t, e, dealID, "pricing_internal.xlsx", minimalXLSX(t))
	var withdrawnDoc AnyMap
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/documents", AnyMap{"attachment_id": withdrawn, "group_key": "commercial", "source": "manual"}, nil, &withdrawnDoc)
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/threads", AnyMap{"document_id": withdrawnDoc["id"], "body": "note on pricing", "source": "manual"}, nil, nil)
	e.Call(t, "DELETE", "/v1/deal-rooms/"+room.roomID+"/documents/"+withdrawnDoc["id"].(string), nil,
		map[string]string{"If-Match": fmt.Sprint(withdrawnDoc["version"])}, nil)
	var visible AnyMap
	publicCall(t, e, "GET", "/v1/public/rooms/threads", nil, bearer(laura), &visible)
	for _, th := range visible["data"].([]any) {
		if m, _ := th.(map[string]any); m["document_id"] == withdrawnDoc["id"] {
			t.Fatalf("a thread on a withdrawn document still reaches the buyer: %v", m)
		}
	}

	// Paused: the conversation reads, but nobody on the buyer's side writes.
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/pause", AnyMap{}, nil, nil)
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{"body": "hello?"}, bearer(laura), nil); status != http.StatusConflict {
		t.Fatalf("thread while paused = %d, want 409", status)
	}
}

// A buyer who kept a thread id cannot go on speaking in it after its document
// leaves the room.
//
// The list already hides such a thread. Without the same rule on the write, a
// buyer holding the id from an earlier read could reply — and the reply call
// hands back the whole conversation, so hiding it from the list alone would be
// a curtain rather than a gate.
func TestAThreadClosesToTheBuyerWhenItsDocumentLeavesTheRoom(t *testing.T) {
	t.Parallel()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blobstore.NewMemory()))
	e.BootstrapWorkspace(t)
	room := openRoomWithABuyer(t, e)
	var roomRow AnyMap
	e.Call(t, "GET", "/v1/deal-rooms/"+room.roomID, nil, nil, &roomRow)
	dealID, _ := roomRow["deal_id"].(string)
	attachmentID := uploadDealFile(t, e, dealID, "terms.pdf", []byte("%PDF-TERMS"))
	var doc AnyMap
	e.Call(t, "POST", "/v1/deal-rooms/"+room.roomID+"/documents", AnyMap{
		"attachment_id": attachmentID, "group_key": "legal", "source": "manual",
	}, nil, &doc)
	docID, _ := doc["id"].(string)

	var session AnyMap
	publicCall(t, e, "POST", "/v1/public/rooms/exchange", AnyMap{"credential": room.credential}, nil, &session)
	token, _ := session["session_token"].(string)

	var thread AnyMap
	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads", AnyMap{
		"document_id": docID, "body": "Is clause 4 negotiable?",
	}, bearer(token), &thread); status != http.StatusCreated {
		t.Fatalf("open thread = %d %v", status, thread)
	}
	threadID, _ := thread["id"].(string)

	// The seller takes the document back.
	if status := e.Call(t, "DELETE", "/v1/deal-rooms/"+room.roomID+"/documents/"+docID, nil,
		map[string]string{"If-Match": fmt.Sprint(doc["version"])}, nil); status != http.StatusOK {
		t.Fatalf("remove document = %d", status)
	}

	if status := publicCall(t, e, "POST", "/v1/public/rooms/threads/"+threadID+"/comments",
		AnyMap{"body": "still there?"}, bearer(token), nil); status != http.StatusNotFound {
		t.Fatalf("reply after the document left = %d, want 404", status)
	}
}

// minimalXLSX is the smallest zip the upload check takes for a spreadsheet.
func minimalXLSX(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"[Content_Types].xml", "xl/workbook.xml"} {
		if _, err := zw.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
