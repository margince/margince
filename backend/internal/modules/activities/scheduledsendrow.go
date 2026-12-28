// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// originKindReply is the origin of a message that answers a conversation.
const originKindReply = "reply"

func originKind(o SendOrigin) string {
	if o.isReply() {
		return originKindReply
	}
	return "account"
}

// frozenOrigin rebuilds the origin a scheduled row stores. Its links are asked
// about again when it resolves, because access can change while a message waits.
func frozenOrigin(kind string, anchor ids.UUID, links, also []ActivityLinkInput) (SendOrigin, error) {
	if kind != originKindReply {
		return FromAccount(links), nil
	}
	if anchor.IsZero() {
		return SendOrigin{}, errors.New("scheduled send: a reply with no anchor")
	}
	return FromActivity(ids.ActivityID{UUID: anchor}).AlsoFiledUnder(also), nil
}

// nullableAnchor is the anchor a reply continues, or nil for an account-started
// message. A nil typed pointer is SQL NULL for pgx.
func nullableAnchor(o SendOrigin) *ids.UUID {
	if o.isReply() {
		anchor := o.anchor.UUID
		return &anchor
	}
	return nil
}

// freshScheduledRow is the row a scheduling writes, as the list and the detail
// read it back. The 201 and the GET are one record. A create answer without the
// records or the claim would let a client ask the engine about another message.
// The account-send preview also refuses a message that names no records.
func freshScheduledRow(origin SendOrigin, in SendEmailInput, sched SendSchedule, scheduledBy ids.UUID) ScheduledSend {
	return ScheduledSend{
		frozen:           freezePayload(in),
		ID:               ids.NewV7(),
		Status:           ScheduledStatusScheduled,
		ScheduledAt:      sched.At.UTC(),
		ScheduledTZ:      sched.TZ,
		OriginKind:       originKind(origin),
		Anchor:           origin.anchor,
		Subject:          in.Subject,
		Recipients:       in.Recipients,
		Cc:               in.Cc,
		Bcc:              in.Bcc,
		Body:             in.Body,
		ScheduledBy:      scheduledBy,
		Links:            origin.links,
		Context:          in.Context,
		MarketingPurpose: in.MarketingPurpose,
		ConsentPurpose:   in.ConsentPurpose,
		Evidence:         in.Evidence,
		Version:          1,
	}
}

// marshalAlsoLinks freezes the records a reply was told to file under beyond
// its anchor's, so a scheduled reply files as an immediate one does. The fire
// cannot work out which records the caller meant, so they are stored. The
// anchor's own links are resolved at fire. It is null when there are none, and
// on an account origin, whose whole set is origin_links.
func marshalAlsoLinks(o SendOrigin) ([]byte, error) {
	if !o.isReply() || len(o.also) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(o.also)
	if err != nil {
		return nil, fmt.Errorf("scheduled send: freezing the added record links: %w", err)
	}
	return raw, nil
}

// marshalOriginLinks freezes an account-started message's records.
func marshalOriginLinks(o SendOrigin) ([]byte, error) {
	if o.isReply() {
		// A reply inherits its links from the anchor, so there are none to
		// freeze. A nil []byte is SQL NULL, which is what the origin-shape
		// CHECK requires of a reply row.
		return nil, nil
	}
	// An account origin always carries a list. The shape check rejects null,
	// which is what a nil Go slice encodes as.
	links := o.links
	if links == nil {
		links = []ActivityLinkInput{}
	}
	raw, err := json.Marshal(links)
	if err != nil {
		return nil, fmt.Errorf("scheduled send: freezing the record links: %w", err)
	}
	return raw, nil
}
