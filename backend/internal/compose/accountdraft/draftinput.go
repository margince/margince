// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

// What the shared writer needs of this folded record, and nothing about what it
// is grounded in. Its own file rather than input.go's tail: the fold is a long
// read of a 360, and these six methods are a contract with draftcore.

import (
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// The draftcore.Input contract: what the shared writer needs of a folded
// record, and nothing about what this one is grounded in.

// Fenced is what the model sees. The caller's own intent is removed because it
// rides the user turn OUTSIDE the fence — it is the one input they typed rather
// than untrusted text read off somebody's mail.
//
//craft:ignore naked-any the writer marshals this to JSON and reads nothing off it; the two surfaces return different structs, so a concrete type here would be one of them and exclude the other.
func (in Input) Fenced() any {
	in.Intent = ""
	return in
}

// WrittenInto is the correspondence this draft is written into.
//
// Not called Envelope: this struct already has a FIELD by that name, and the
// shared writer needs a method it can ask through an interface.
func (in Input) WrittenInto() draftfloor.Envelope { return in.Envelope }

// Steering is the caller's own words.
func (in Input) Steering() string { return in.Intent }

// Revises is whether the salesperson is changing a draft already on screen.
func (in Input) Revises() bool { return in.RewriteOf != "" }

// GreetingNames are the two names a greeting-line repair looks for. Both,
// because the register decides which one opens the message.
func (in Input) GreetingNames() (string, string) {
	return in.Recipient.FirstName, in.Recipient.LastName
}

// CoRecipientNames is empty: an account draft goes to one recipient.
func (in Input) CoRecipientNames() []string { return nil }

// Addresses is where the draft goes: the recipient's own, when the record
// carries one.
func (in Input) Addresses() []string {
	if in.Recipient.Email == "" {
		return nil
	}
	return []string{in.Recipient.Email}
}

// SuppliedLinks are the links our side wrote or was given. Those are the
// booking link, the instruction, the draft on screen and our sent openings.
func (in Input) SuppliedLinks() []string {
	own := []string{in.Intent, in.RewriteOf, in.Subject}
	for _, act := range in.Recent {
		if act.OurMail {
			own = append(own, act.Snippet)
		}
	}
	return draftcore.SuppliedLinks(in.Envelope, own...)
}

// Subjects are the recipient, by id and address, and every activity the
// payload quotes.
func (in Input) Subjects() *model.Subjects {
	var activities []string
	for _, a := range in.Recent {
		activities = append(activities, a.ID)
	}
	if in.Commitment != nil {
		activities = append(activities, in.Commitment.ID)
	}
	about := model.SubjectsOf([]string{in.Recipient.ID}, activities)
	about.Addresses = in.Addresses()
	if company, err := ids.Parse(in.CompanyID); err == nil {
		about.Companies = []ids.UUID{company}
	}
	return about
}
