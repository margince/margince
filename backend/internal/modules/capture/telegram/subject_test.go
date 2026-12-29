// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

// InScopeSubjects decides, before a single byte is persisted, whose account an
// update belongs to and whether the update is one this connector captures at
// all. The poller stores nothing when it answers empty, so every shape
// Telegram actually posts is asserted here — an over-generous answer puts a
// verbatim payload in the only-copy store with no subject any erasure could
// reach it by.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A message's subject is its sender. Reading the CHAT instead would agree with
// this fixture — a private chat's id is the sender's own — and disagree with
// the identity Normalize mints, which is what the suppression list is keyed on.
func TestInScopeSubjectsReadsAMessagesSender(t *testing.T) {
	got, err := InScopeSubjects([]byte(telegramUpdateFixture))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if !slices.Equal(got, []string{"555"}) {
		t.Errorf("accounts = %v, want [555] — the sender of the fixture message", got)
	}
}

// A my_chat_member update's subject is the private CHAT, whose id is the
// customer's own account. new_chat_member.user is the BOT: an extractor reading
// it would hand the suppression probe an id no Contact carries, so an erased
// subject's block/unblock report would be persisted verbatim.
func TestInScopeSubjectsReadsAMembershipUpdatesChatNotTheBot(t *testing.T) {
	got, err := InScopeSubjects([]byte(telegramBlockedFixture))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if !slices.Equal(got, []string{"556"}) {
		t.Errorf("accounts = %v, want [556] — the customer's chat, not bot 42", got)
	}
}

// A group message names no subject this installation may keep. Design §1 puts
// group chats out of scope, so no record is ever made of one — which means no
// contact_channel_identity, which means neither the erasure raw purge nor the
// subject-access raw section can ever reach the stored payload again. Answering
// with the sender's account here would let the poller store their id, handle,
// names and every word they wrote, permanently and unerasably.
func TestInScopeSubjectsRefusesAGroupChat(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 902,
		"message": {
			"message_id": 3,
			"chat": {"id": -100123, "type": "supergroup", "title": "Acme staff"},
			"from": {"id": 557, "username": "grouptalker", "first_name": "Gina"},
			"date": 1690000300,
			"text": "/help with the invoice"
		}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — a group message must never be persisted", got)
	}
}

// The same rule for the other update kind: a my_chat_member in a group reports
// the BOT being added or removed, so no customer's reachability changed and
// there is nobody the payload could later be erased by.
func TestInScopeSubjectsRefusesAGroupMembershipUpdate(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 903,
		"my_chat_member": {
			"chat": {"id": -100124, "type": "group", "title": "Acme staff"},
			"new_chat_member": {"user": {"id": 42, "is_bot": true}, "status": "member"}
		}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — the bot joining a group is not a customer", got)
	}
}

// A supergroup id under a `private` label is still a supergroup: Telegram
// numbers those chats negative, and the type field is only the payload's claim
// about itself. This must answer the same as the honestly-labelled group above,
// and it must answer the same as Normalize — the poller persists on the
// strength of this function while Normalize decides what is captured, so an
// admitted update Normalize then skips is a verbatim payload stored with no
// contact_channel_identity any erasure could reach it by.
func TestInScopeSubjectsRefusesAGroupIDWearingThePrivateLabel(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 905,
		"message": {
			"message_id": 5,
			"chat": {"id": -100126, "type": "private"},
			"from": {"id": 560, "username": "grouptalker"},
			"date": 1690000400,
			"text": "mislabelled"
		}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — a negative chat id is a group however the payload labels itself", got)
	}
}

// The account read out of a membership update is the chat's own id, so the same
// rule decides both halves there: a negative id names no account, and probing
// the suppression list with one would ask about a key no Contact carries.
func TestInScopeSubjectsRefusesANonAccountSender(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 906,
		"message": {
			"message_id": 6,
			"chat": {"id": 1002, "type": "private"},
			"from": {"id": -561},
			"date": 1690000500,
			"text": "who owns this id?"
		}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — a negative sender id is not an account", got)
	}
}

// A message with no `from` at all decodes to sender id 0, which is not an
// account: every anonymous sender would share it, so probing the suppression
// list with "0" would ask about a key no human can own — and, worse, one that
// an erasure could arm for all of them at once.
func TestInScopeSubjectsOmitsAnAbsentSender(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 900,
		"message": {"message_id": 1, "chat": {"id": 1001, "type": "private"}, "text": "anonymous"}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — sender id 0 is not an account", got)
	}
}

// An update kind this connector does not subscribe to names no subject, and
// that is not a fault: nothing downstream would capture it, so persisting it
// would leave the same unreachable payload a group message would.
func TestInScopeSubjectsReportsNoSubjectForAnUnrelatedUpdate(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{"update_id": 901, "poll": {"id": "7"}}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none", got)
	}
}

// The Bot API posts exactly one kind per update. A payload carrying two is a
// shape nothing here classifies, so it fails closed rather than admitting one
// half of itself on the strength of the other.
func TestInScopeSubjectsRefusesAnUpdateCarryingBothKinds(t *testing.T) {
	got, err := InScopeSubjects([]byte(`{
		"update_id": 904,
		"message": {
			"message_id": 4,
			"chat": {"id": -100125, "type": "supergroup"},
			"from": {"id": 558},
			"text": "smuggled"
		},
		"my_chat_member": {
			"chat": {"id": 559, "type": "private"},
			"new_chat_member": {"user": {"id": 42, "is_bot": true}, "status": "member"}
		}
	}`))
	if err != nil {
		t.Fatalf("InScopeSubjects: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("accounts = %v, want none — a private membership report must not admit a group message riding with it", got)
	}
}

// Undecodable bytes are an error, never an empty answer: an empty answer reads
// as "nothing to capture", and the poller's own refusal branch already covers the
// updates it may not store — folding a decode fault in there would hide it among
// the group chats.
func TestInScopeSubjectsRefusesUndecodableBytes(t *testing.T) {
	if _, err := InScopeSubjects([]byte(`{"update_id":`)); err == nil {
		t.Error("InScopeSubjects accepted truncated JSON — a decode fault must not read as 'nothing to capture'")
	}
}

// What this connector asks Telegram to send and what this parser can read are
// one decision: AllowedUpdates registers the subscription, subjectEnvelope
// decodes it. Widening only the subscription lands the new kind in
// InScopeSubjects' default arm, which answers "no subject" — and an empty
// answer is the poller's refusal test, so a real customer message is discarded
// at ingress with no error, no record and nothing to find afterwards. Widening
// only the envelope is the milder half of the same drift: a decode arm for
// updates that never arrive.
//
// Both sets are DERIVED — the envelope by reflection, the subscription from the
// declaration the poller actually spends — because a set restated here would
// agree with itself forever, which is exactly the failure being guarded
// against.
func TestEveryAllowedUpdateKindHasASubjectArm(t *testing.T) {
	decoded := subjectEnvelopeUpdateKinds(t)
	subscribed := slices.Sorted(slices.Values(AllowedUpdates()))
	if !slices.Equal(decoded, subscribed) {
		t.Errorf("subjectEnvelope decodes %v but the connector subscribes to %v — the kinds only one side knows about are dropped silently at ingress",
			decoded, subscribed)
	}
}

// subjectEnvelopeUpdateKinds reads the update kinds the parser can decode off
// subjectEnvelope's JSON tags, which are the Bot API's own names for them.
func subjectEnvelopeUpdateKinds(t *testing.T) []string {
	t.Helper()
	envelope := reflect.TypeFor[subjectEnvelope]()
	kinds := make([]string, 0, envelope.NumField())
	for field := range envelope.Fields() {
		tag, ok := field.Tag.Lookup("json")
		if !ok {
			t.Fatalf("subjectEnvelope.%s carries no json tag, so the update kind it decodes cannot be derived", field.Name)
		}
		name, _, _ := strings.Cut(tag, ",")
		kinds = append(kinds, name)
	}
	slices.Sort(kinds)
	return kinds
}

// A forwarded message holds its author's words and name, so the author is a
// subject beside the sender. An unnamed author has no account to add, and a
// message out of scope names nobody at all.
func TestInScopeSubjectsNamesTheAuthorOfAForward(t *testing.T) {
	const author = `{"type":"user","date":1690000000,"sender_user":{"id":777,"first_name":"Anna"}}`
	const message = `{"message_id":7,"chat":{"id":555,"type":"%s"},"from":{"id":555},"date":1690000100,"text":"see below","forward_origin":%s}`
	for name, tc := range map[string]struct {
		kind, chat, origin string
		want               []string
	}{
		"a named author":              {"message", "private", author, []string{"555", "777"}},
		"an edit":                     {"edited_message", "private", author, []string{"555", "777"}},
		"through a business account":  {"business_message", "private", author, []string{"555", "777"}},
		"the sender's own message":    {"message", "private", `{"type":"user","sender_user":{"id":555}}`, []string{"555"}},
		"an author who hides":         {"message", "private", `{"type":"hidden_user","sender_user_name":"Anna"}`, []string{"555"}},
		"an author with no usable id": {"message", "private", `{"type":"user","sender_user":{"id":0}}`, []string{"555"}},
		"a group chat":                {"message", "group", author, nil},
		"an answer to a forward":      {"message", "private", `null,"reply_to_message":{"message_id":3,"forward_origin":` + author + `}`, []string{"555", "777"}},
		"an answer across chats":      {"message", "private", `null,"external_reply":{"origin":` + author + `}`, []string{"555", "777"}},
		"the same author twice":       {"message", "private", author + `,"external_reply":{"origin":` + author + `}`, []string{"555", "777"}},
	} {
		update := fmt.Sprintf(`{"update_id":901,%q:`+message+`}`, tc.kind, tc.chat, tc.origin)
		got, err := InScopeSubjects([]byte(update))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: accounts = %v, want %v", name, got, tc.want)
		}
	}
}
