// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The chat-capture hook a unit may register is part of the published
// extension surface.
//
//margince:extension-surface

package extension

import (
	"context"
	"errors"
	"fmt"
	"regexp"
)

// ChatView is what a chat hook may read about one captured chat message.
// It carries no attachment and no address. Text is empty when the message is
// held or marked confidential, so a hook never reads what a colleague may not.
type ChatView struct {
	// Provider is the chat provider's key, for example "telegram".
	Provider string
	// Channel is core's opaque thread key for the conversation, such as
	// "telegram:scope:room". It is not the provider's own conversation id.
	Channel string
	// Sender is the provider's own name for the sender. It is untrusted text.
	Sender string
	// Text is the start of the message, at most ChatTextCharacters characters.
	Text string
}

// ChatTextCharacters is how many characters of a message ChatView.Text holds.
const ChatTextCharacters = 2000

// ChatLabelLimit is how many labels one chat message may be filed under by hooks.
const ChatLabelLimit = 5

// ChatViewReads names the parts of a chat message a hook reads, in the words
// the manifest shows an operator.
func ChatViewReads() []string {
	return []string{"provider", "channel", "sender", "text"}
}

// ChatCounterparty is how core will file a chat message under the human who
// sent it. A hook may only narrow it.
type ChatCounterparty struct {
	// DisplayName is the name a new contact is created with. A hook may replace
	// it, and an empty answer keeps core's name.
	DisplayName string
	// LinkOnly files the message under a contact the sender already has and
	// creates none. A hook may set it and never clear it.
	LinkOnly bool
	// Hold files the message held: only its participants read it until its owner
	// opens it, and the contact is filed link-only. It is never a drop or a
	// delete. A hook may set it and never clear it.
	Hold bool
	// LabelIDs are ids of labels the workspace already defines, one per slot and
	// empty slots unused, to file the
	// sender's contact under. A hook may only add: it cannot create a label, name
	// one that is retired or unknown (core skips it), or remove one. At most
	// ChatLabelLimit are kept, a label changes who reads nothing, and a label a human removed stays
	// removed. Core files none when the answer is a hold.
	LabelIDs [ChatLabelLimit]string
	// Reason is one of the unit's declared ChatHooks.Reasons. A hook that
	// changes the result must name one, or core ignores the change.
	Reason string
}

// ChatHooks are the behavior a unit registers in chat capture. The hook may be
// nil. A hook writes nothing and reads only its ChatView. Hooks run in
// unit-name order, each seeing the previous result. A hook that fails, panics
// or runs over its limit decides nothing, and core files the message as it
// would without it. A change that names no declared reason is ignored. A hook
// may hold a message, never drop it.
type ChatHooks struct {
	// Counterparty adjusts how core files a captured chat message under its
	// sender. It runs after the message is stored and before the contact is
	// ensured, and it cannot stop the capture: the message is filed either way.
	Counterparty func(ctx context.Context, chat ChatView, who ChatCounterparty) (ChatCounterparty, error)
	// BirthHold runs while the message is being stored, after its row is inserted
	// and the rest of its capture work is done. It may only hold the message.
	// It runs only for a message open to the whole workspace, so a held or
	// restricted message never reaches it. Only Hold in the answer counts: an
	// answer that also asks for a name, link-only filing or a label is ignored
	// whole. The hold is written in the same transaction as the row.
	// A failure or a call over the limit decides nothing, and capture goes on.
	BirthHold func(ctx context.Context, chat ChatView, who ChatCounterparty) (ChatCounterparty, error)
	// RecapInput may add facts to what the chat_summary model reads about a
	// channel's record, before the model is asked. See RecapFacts.
	RecapInput func(ctx context.Context, recap RecapView, facts RecapFacts) (RecapFacts, error)
	// RecapOutput may adjust the recap note's words after the model answered and
	// before the note is written. See RecapNote. It never sees the messages.
	RecapOutput func(ctx context.Context, recap RecapView, note RecapNote) (RecapNote, error)
	// Reasons are the keys the unit's answers may give, lower snake case.
	Reasons []string
}

// chatReasonLimit is how many reasons one unit may declare for its chat hook.
const chatReasonLimit = 16

var chatReasonGrammar = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Validate holds the declared reasons to the key grammar. A key is lower snake
// case of at most 40 characters and unique, and a unit with a hook declares at
// least one.
func (h ChatHooks) Validate() error {
	if (h.Counterparty != nil || h.BirthHold != nil || h.RecapInput != nil || h.RecapOutput != nil) && len(h.Reasons) == 0 {
		return errors.New("a chat hook needs at least one declared reason, or every change it makes is ignored")
	}
	if len(h.Reasons) > chatReasonLimit {
		return fmt.Errorf("a unit may declare at most %d chat hook reasons, not %d", chatReasonLimit, len(h.Reasons))
	}
	seen := map[string]bool{}
	for _, key := range h.Reasons {
		if !chatReasonGrammar.MatchString(key) {
			return fmt.Errorf("chat hook reason %q is not a key (lower snake case, at most 40 characters)", key)
		}
		if seen[key] {
			return fmt.Errorf("chat hook reason %q is declared twice", key)
		}
		seen[key] = true
	}
	return nil
}
