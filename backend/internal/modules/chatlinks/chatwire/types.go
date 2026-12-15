// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatwire

import (
	"slices"
	"strings"
	"time"
)

// Bot is the bot the token belongs to.
type Bot struct {
	Capabilities []string `json:"capabilities,omitempty"`
	ID           string   `json:"bot_id"`
	Name         string   `json:"team"`
	TeamID       string   `json:"team_id"`
}

// Channel is one channel as the bot sees it.
type Channel struct {
	NativeID       string `json:"id,omitempty"`
	PostingAllowed *bool  `json:"posting_allowed,omitempty"`
	Slug           string `json:"slug"`
	Name           string `json:"name"`
	IsPrivate      bool   `json:"is_private"`
	IsArchived     bool   `json:"is_archived"`
	BotIsMember    bool   `json:"bot_is_member"`
}

// Message carries the provider message and root identifiers. Seq preserves
// the ordered cursor used by existing Dispact links.
type Message struct {
	WriteRef string
	// Subject is the root message's subject, empty when the poster typed none.
	// It stays out of JSON so the content digest of a thread does not move.
	Subject    string `json:"-"`
	NativeID   string
	RootID     string
	ChannelID  string
	Deleted    bool
	TS         string
	Seq        int64
	ThreadTS   string
	ReplyCount int
	UserName   string
	UserEmail  string
	Text       string
	PostedAt   time.Time
	EditedAt   time.Time
	Subtype    string
	IsBot      bool
	Files      []File
}

// File is a file attached to a message, as the history read lists it. Its
// content is never read.
type File struct {
	Name     string
	MimeType string
}

// HistoryPage is one page of a channel's history, oldest first.
type HistoryPage struct {
	HasMore    *bool
	Messages   []Message
	NextCursor *int64
}

// Posted is the chat's answer to a post. ID is the message's TS, the handle
// an edit names it by.
type Posted struct {
	ID  string
	Seq int64
}

// MemberResult says what happened to each email a channel was opened to.
type MemberResult struct {
	Added, AlreadyMember []string
	// NotInChat have no active chat account: unknown, a guest, or deactivated.
	NotInChat []string
	// NotInAudience have an account the chat's admin has not opened the app to.
	NotInAudience []string
	// NotAdded have an account the chat would not add for another reason: a
	// scope the bot lacks, or a failed add.
	NotAdded []string
}

// Refusal is why the chat left one address out, as the member who asked can
// act on it.
type Refusal int

// The refusals, from "added" to "refused for a reason only an admin sees".
const (
	Admitted Refusal = iota
	RefusedNotInChat
	RefusedNotInAudience
	RefusedOther
)

// Of says what happened to email, matched without regard to case. An address
// the result does not name was not added.
func (r MemberResult) Of(email string) Refusal {
	in := func(list []string) bool {
		return slices.ContainsFunc(list, func(e string) bool { return strings.EqualFold(e, email) })
	}
	switch {
	case in(r.Added) || in(r.AlreadyMember):
		return Admitted
	case in(r.NotInChat):
		return RefusedNotInChat
	case in(r.NotInAudience):
		return RefusedNotInAudience
	}
	return RefusedOther
}
