// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// What one brief is written from.
//
// Nothing here re-queries. Every field is folded out of the meeting read and
// the composite 360 the caller already made, which is what makes the brief's
// scope exactly the reader's own scope without a second set of gates to keep in
// agreement.

import (
	"encoding/json"
	"time"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	"github.com/margince/margince/backend/internal/compose/contactcontext"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/datenotation"
	"github.com/margince/margince/backend/internal/shared/kernel/dealrole"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/moneynotation"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Input is the room, the deal, what was promised, and what recently happened.
type Input struct {
	Language   string `json:"-"`
	ActivityID string
	Subject    string
	StartsAt   time.Time
	// StartsDateOnly says StartsAt is a day meeting's anchor, so only its date
	// is known (MarshalJSON).
	StartsDateOnly bool `json:"-"`
	// DurationSeconds is the booked length, for the header; nil when unset.
	DurationSeconds *int32 `json:"-"`
	// Now is the instant the brief was assembled: one clock for every "days ago".
	// The prompt reads Today instead, so a repeat read hits the model cache.
	Now time.Time `json:"-"`
	// Zone is the installation zone every "N days ago" in the brief is counted
	// in: the zone the reader sees the dates in.
	Zone *time.Location
	// Dates is how the installation writes a day and a time, with Zone.
	Dates datenotation.Notation `json:"-"`

	Company string
	Deal    *DealIn
	// Project is the body of work the meeting belongs to, when it is filed
	// under one. It is what gives a DELIVERY meeting a goal: months after
	// close-won there is often no open deal, and the section that leads the
	// brief fell silent exactly when the engagement was the whole point.
	Project   *ProjectIn
	Attendees []AttendeeIn
	// Commitments are the room's open promises and questions, ours and theirs,
	// flattened across attendees because the reader asks "what is outstanding
	// with these contacts", not "what is outstanding with each of them".
	Commitments []ClaimIn
	// Recent is the newest captured conversation with the lead attendee first.
	Recent []ActIn
	// PriorMeetings are the last times this same room met, newest first. It is
	// what a recurring delivery review opens wanting: not the state of play,
	// but what was agreed here last time.
	PriorMeetings []PriorMeetingIn
	// LastSpokeAt is when the READER last dealt with anyone in the room — the
	// baseline "what changed" is measured from. Nil is first contact.
	LastSpokeAt *Occurred
	// LastTouchAt is the newest conversation with anyone in the room before
	// this meeting. Nil means nothing was ever captured with any of them.
	LastTouchAt *Occurred
	// DealMoves are what happened to the DEAL since LastSpokeAt — stage moves,
	// offers issued, what the buyer did in the Deal Room. Empty when nothing
	// moved, when the meeting is about no deal, or when this reader may not
	// see the part that moved.
	DealMoves []DealMoveIn
	// History is the room's whole readable correspondence within the last year,
	// as metadata: what happened and when, not what it said. It is what the
	// account arc is built from, and it is deliberately NOT in the prompt —
	// `json:"-"` — because two hundred rows would spend the model's budget on
	// what the arc has already condensed into five moments.
	History []HistoryIn `json:"-"`
	// Excerpts are the bodies of the few conversations the arc says matter,
	// bounded and audience-gated. Also out of the sections prompt: the plan is
	// what reads them.
	Excerpts []ExcerptIn `json:"-"`
	// LooksKept are promises of ours an accepted invitation shows are probably
	// kept. They are not in Commitments, so nothing plans around them.
	LooksKept []LooksKeptIn
	// CompanyHistory is what other contacts at the room's company already
	// exchanged with us in the last year, newest topics first per contact. It
	// holds only rows this reader may open.
	CompanyHistory []CompanyTopicIn
	// CompanyWithheld counts company conversations the reader may know of and
	// not open, for the history omission.
	CompanyWithheld int `json:"-"`
	// Seats are the COLLEAGUES in this room, as against the attendees, who are
	// the counterparty. The coaching projection reads them to ask whether this
	// reader is a lead looking at somebody else's meeting. Out of the prompt:
	// who on our side is in the room is not a fact about the account.
	Seats []ids.UUID `json:"-"`
	// RoomHidden says this reader holds no deal_room grant, so whatever the
	// buyer did in the room is missing from DealMoves. Rendered as an omission
	// rather than left silent: a brief that cannot see the room reads exactly
	// like a brief about a deal with no room.
	RoomHidden bool
}

// RailLabel is what the AI-activity rail calls this meeting: its subject line,
// which is how the calendar and the timeline name it — or the company when the
// meeting was booked without one, because "preparing Acme" still tells the
// reader whose meeting it is and an empty label would tell them nothing.
func (in Input) RailLabel() string {
	if in.Subject != "" {
		return in.Subject
	}
	return in.Company
}

// DealIn is the deal this meeting is about.
type DealIn struct {
	ID    string
	Name  string
	Stage string
	// AmountMinor is the integer the column holds, in minor units, and nil
	// when the deal has no amount. It never reaches the model: a raw 1850000
	// EUR reads as 1,850,000 euros, so MarshalJSON writes it in major units.
	AmountMinor *int64 `json:"-"`
	Currency    string
	CloseDate   *time.Time
	// lang is the brief's language, which decides the digit marks of amount.
	lang textlang.Lang
}

// inLanguage is the deal as a brief in lang shows it: 12.345,00 in German.
func (d *DealIn) inLanguage(lang string) *DealIn {
	if d == nil {
		return nil
	}
	worded := *d
	worded.lang = textlang.Lang(lang)
	return &worded
}

// MarshalJSON adds the amount in major units: "18,500.00" for 1850000 EUR, and
// "1,850,000" for the same integer in JPY. values.MajorUnits owns that scale.
// A zero amount is stated as zero. Only a deal with no amount or no currency
// carries no amount.
func (d DealIn) MarshalJSON() ([]byte, error) {
	type plain DealIn // no methods, so no recursion back into this one
	var amount string
	if d.AmountMinor != nil && d.Currency != "" {
		amount = moneynotation.Grouped(*d.AmountMinor, d.Currency, d.lang)
	}
	return json.Marshal(struct {
		plain
		Amount string `json:"amount,omitempty"`
	}{plain: plain(d), Amount: amount})
}

// PriorMeetingIn is one earlier meeting with somebody from this room.
type PriorMeetingIn struct {
	ID       string
	Subject  string
	StartsAt Occurred
}

// foldPriorMeetings maps the read rows into the brief's own shape.
func foldPriorMeetings(rows []priorMeeting) []PriorMeetingIn {
	out := make([]PriorMeetingIn, 0, len(rows))
	for _, row := range rows {
		out = append(out, PriorMeetingIn{
			ID: row.ID.String(), Subject: row.Subject, StartsAt: row.StartsAt,
		})
	}
	return out
}

// ProjectIn is the engagement this meeting is part of.
type ProjectIn struct {
	ID            string
	Name          string
	Key           string
	Phase         string
	TargetEndDate *time.Time
}

// AttendeeIn is one contact in the room.
type AttendeeIn struct {
	ContactID string
	FullName  string
	Title     string
	DealRole  string
	LastTouch *Occurred
	FirstTime bool
}

// ClaimIn is one thing somebody in the room said. The kind rides along because
// "they promised to send it" and "we promised to send it" are opposite
// obligations, and the body alone loses which one it was.
type ClaimIn struct {
	ContactName string
	// AlsoTo names the other attendees the same claim was filed for
	// (foldSameClaims), so one promise is said once to all of them.
	AlsoTo   []string
	Kind     string
	Body     string
	Status   string
	SourceID string
	// SourceLabel names the conversation in prose, so a sentence can say where
	// the promise was made without pasting a record id into the text.
	SourceLabel string
	DueAt       *time.Time
	// OccurredAt is when the claim was made, for ranking the newer first.
	OccurredAt *Occurred
	// StatedBy names the buyer-side contact who wrote the conversation the
	// claim was read from (buyerAuthor). Empty when a colleague, a sending
	// system or nobody known wrote it, so the claim is no one's own words.
	StatedBy string `json:"-"`
}

// markStatedBy names who wrote each claim's source conversation.
func markStatedBy(claims []ClaimIn, statedBy map[string]string) {
	for i := range claims {
		claims[i].StatedBy = statedBy[claims[i].SourceID]
	}
}

// ActIn is one recent conversation as the brief reads it. Every field here is
// marshalled straight into the model's prompt (encodeInput), so this struct
// carries only what a reader may already see — WithCounterpart is where a
// conversation outside this caller's audience is kept out, not a flag on it
// here that the prompt would then have to be trusted to honour.
type ActIn struct {
	ID        string
	Kind      string
	Subject   string
	Direction string
	At        time.Time
	// DateOnly says At is a day entry's anchor (Input.MarshalJSON).
	DateOnly bool `json:"-"`
	// WroteOurSide and SideKnown are activities.WroteItOurSide for this row, for
	// the sentence Go writes; the prompt reads the same side as Direction.
	WroteOurSide bool `json:"-"`
	SideKnown    bool `json:"-"`
	// Speaker says who wrote this row (contactbrief.SpeakerFor), because the
	// direction names the transport and not the author. Absent when the record
	// names no author.
	Speaker *contactbrief.Speaker `json:"speaker,omitempty"`
}

// FromMeeting folds the gated meeting read into the brief's input.
func FromMeeting(room meeting, perAttendee map[ids.UUID][]crmcontracts.ConversationClaim, now time.Time) Input {
	in := Input{
		ActivityID: room.ID.String(),
		Subject:    room.Subject,
		StartsAt:   room.StartsAt.UTC(),
		Now:        now,
		// The meeting read states the precision with the start it describes.
		StartsDateOnly:  room.DateOnly,
		DurationSeconds: room.DurationSeconds,
	}
	if room.Deal != nil {
		in.Deal = &DealIn{
			ID:          room.Deal.ID.String(),
			Name:        room.Deal.Name,
			Stage:       room.Deal.Stage,
			Currency:    room.Deal.Currency,
			CloseDate:   room.Deal.CloseDate,
			AmountMinor: room.Deal.AmountMinor,
		}
	}
	if room.Project != nil {
		in.Project = &ProjectIn{
			ID:            room.Project.ID.String(),
			Name:          room.Project.Name,
			Key:           room.Project.Key,
			Phase:         room.Project.Phase,
			TargetEndDate: room.Project.TargetEndDate,
		}
	}
	for _, attendee := range room.Attendees {
		in.Attendees = append(in.Attendees, AttendeeIn{
			ContactID: attendee.ContactID.String(),
			FullName:  attendee.FullName,
			Title:     attendee.Title,
			DealRole:  dealrole.Recorded(attendee.DealRole),
			LastTouch: attendee.LastTouch.occurred(),
			FirstTime: attendee.firstTime(),
		})
		in.LastTouchAt = latest(in.LastTouchAt, attendee.LastTouch.occurred())
		in.Commitments = append(in.Commitments, foldClaims(attendee.FullName, perAttendee[attendee.ContactID])...)
		in.LooksKept = append(in.LooksKept, foldLooksKept(attendee.FullName, perAttendee[attendee.ContactID])...)
	}
	in.Commitments = foldSameClaims(in.Commitments)
	return in
}

// foldClaims turns one attendee's claims into the brief's shape, dropping the
// dismissed ones.
//
// A dismissed claim is one a human said was never true. Writing prep from it
// would resurrect it in front of the contact it was wrong about, which is the
// worst place for the correction to have been ignored.
func foldClaims(contactName string, found []crmcontracts.ConversationClaim) []ClaimIn {
	out := make([]ClaimIn, 0, len(found))
	for _, claim := range found {
		if claim.Status == crmcontracts.ConversationClaimStatusDismissed || notCurrentPromise(claim) || claim.LooksKept != nil || claim.AutoKept != nil {
			continue
		}
		folded := ClaimIn{
			ContactName: contactName,
			Kind:        string(claim.Kind),
			Body:        claim.Body,
			Status:      string(claim.Status),
			SourceID:    ids.UUID(claim.SourceActivityId).String(),
			DueAt:       claim.DueAt,
		}
		if claim.OccurredAt != nil {
			folded.OccurredAt = &Occurred{At: *claim.OccurredAt, DateOnly: occurredday.IsDay(claim.OccurredPrecision)}
		}
		if claim.SourceLabel != nil {
			folded.SourceLabel = *claim.SourceLabel
		}
		out = append(out, folded)
	}
	return out
}

// LooksKeptIn is an open promise of ours that an accepted invitation shows is
// probably kept. It is no open driver of the meeting: the prep says it looks
// kept, and the reader settles it.
type LooksKeptIn struct {
	ContactName string
	Body        string
	// Auto marks a promise Margince closed itself. Guest and MeetingAt are
	// empty when the reader may not open the meeting.
	Auto      bool
	Guest     string
	MeetingAt Occurred
	// SourceID is the conversation the promise was made in, which a line about
	// it cites.
	SourceID string
}

// foldLooksKept takes the promises the claims read marks as kept: the open ones
// that look kept, and the ones Margince closed itself.
func foldLooksKept(contactName string, found []crmcontracts.ConversationClaim) []LooksKeptIn {
	var out []LooksKeptIn
	for _, claim := range found {
		if claim.AutoKept != nil && claim.Status == crmcontracts.ConversationClaimStatusDone {
			kept := LooksKeptIn{ContactName: contactName, Body: claim.Body, Auto: true, SourceID: ids.UUID(claim.SourceActivityId).String()}
			if evidence := claim.AutoKept.Evidence; evidence != nil {
				kept.Guest = evidence.GuestName
				kept.MeetingAt = Occurred{At: evidence.MeetingAt, DateOnly: occurredday.IsDay(evidence.MeetingPrecision)}
			}
			out = append(out, kept)
			continue
		}
		if claim.LooksKept == nil || claim.Status != crmcontracts.ConversationClaimStatusOpen {
			continue
		}
		out = append(out, LooksKeptIn{
			ContactName: contactName, Body: claim.Body, Guest: claim.LooksKept.GuestName,
			MeetingAt: Occurred{At: claim.LooksKept.MeetingAt, DateOnly: occurredday.IsDay(claim.LooksKept.MeetingPrecision)},
			SourceID:  ids.UUID(claim.SourceActivityId).String(),
		})
	}
	return out
}

// notCurrentPromise is an open promise the claims read marks as not current
// (needs_review folds in the commitment admission). The commitments card, the
// worklist and the project rollup list only current promises. A prep must not
// plan on work they no longer show.
func notCurrentPromise(claim crmcontracts.ConversationClaim) bool {
	promise := claim.Kind == crmcontracts.ConversationClaimKindCommitmentOurs ||
		claim.Kind == crmcontracts.ConversationClaimKindCommitmentTheirs
	return promise && claim.Status == crmcontracts.ConversationClaimStatusOpen && claim.NeedsReview
}

// WithCounterpart folds in what the lead attendee's own page already knows:
// where they work, and what was last said.
//
// The 360 is the read the contact page itself serves, so anything the brief says
// from it is something the reader could have seen by opening that page. It
// never OVERRIDES the meeting read — the deal on the invite is the deal this
// meeting is about, and the contact's leading open deal may be a different one.
func WithCounterpart(in *Input, view crmcontracts.Contact360) {
	in.Company = currentEmployer(view)
	if in.Deal == nil {
		in.Deal = dealFromView(view)
	}
	if view.Activities == nil {
		return
	}
	for _, activity := range view.Activities.Data {
		if len(in.Recent) == recentCap {
			break
		}
		// A row outside this caller's audience is kept out of Recent the same
		// way an unreadable row is kept out of History's citable set — it
		// reached this read as a date and a count, on the contact's own page,
		// and it must not go on to be the model's or the floor's evidence for
		// a sentence about it. Skipped rather than counted against recentCap,
		// so a withheld row never costs the section a readable one's slot.
		//
		// Spelled as an allow-list, not a deny-list: this feeds the model's
		// prompt, so an unrecognised future content_state must be excluded by
		// default rather than let through because it didn't spell "withheld".
		if activity.ContentState == nil || *activity.ContentState != crmcontracts.ActivityContentStateAvailable {
			continue
		}
		folded := ActIn{
			ID:   ids.UUID(activity.Id).String(),
			Kind: string(activity.Kind),
			At:   activity.OccurredAt.UTC(),
			// A day entry's anchor is no time anybody named (Input.MarshalJSON).
			DateOnly: occurredday.IsDay(activity.OccurredPrecision),
		}
		if activity.Subject != nil {
			folded.Subject = *activity.Subject
		}
		folded.Direction = activities.WriterSide(activity)
		folded.WroteOurSide, folded.SideKnown = activities.WroteItOurSide(activity)
		folded.Speaker = contactbrief.SpeakerFor(activity.Voice)
		in.Recent = append(in.Recent, folded)
	}
}

// recentCap bounds the timeline the deal-state section reads. The brief is a
// two-to-three-minute read; a longer window buys nothing a reader will see.
const recentCap = 10

// dealFromView takes the contact's leading open deal when the invite named no
// deal at all. A meeting linked to no deal is common — the calendar event was
// captured before anyone filed it — and refusing to say what is commercially at
// stake because of that would leave the reader worse informed than the contact
// page they came from.
func dealFromView(view crmcontracts.Contact360) *DealIn {
	if view.Commercial == nil || view.Commercial.Deal == nil {
		return nil
	}
	deal := view.Commercial.Deal
	out := &DealIn{ID: ids.UUID(deal.DealId).String(), Name: deal.Title}
	if deal.Stage != nil {
		out.Stage = *deal.Stage
	}
	out.AmountMinor = deal.AmountMinor
	if deal.Currency != nil {
		out.Currency = *deal.Currency
	}
	if deal.CloseDate != nil {
		closeDate := deal.CloseDate.Time
		out.CloseDate = &closeDate
	}
	return out
}

// currentEmployer names where the counterpart works now. The 360 sorts the
// current-primary employment to index zero, so the first row is the answer.
func currentEmployer(view crmcontracts.Contact360) string {
	return contactcontext.CurrentEmployer(view)
}

// latest keeps the newer of two optional instants, treating nil as "nothing
// captured" rather than as the zero time — the zero time would win every
// comparison and report a relationship as touched in year one.
func latest(current, candidate *Occurred) *Occurred {
	if candidate == nil {
		return current
	}
	if current == nil || candidate.At.After(current.At) {
		return candidate
	}
	return current
}

func derefInt(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// MarshalJSON is the input as the model reads it. A day meeting's start and a
// day entry's time are their dates, never the stored noon.
func (in Input) MarshalJSON() ([]byte, error) {
	type plain Input
	type promptAct struct {
		ActIn
		At string
	}
	recent := make([]promptAct, 0, len(in.Recent))
	for _, act := range in.Recent {
		recent = append(recent, promptAct{ActIn: act, At: occurredday.When(occurredday.Moment{At: act.At, DateOnly: act.DateOnly})})
	}
	return json.Marshal(struct {
		plain
		StartsAt string
		Today    string
		Recent   []promptAct
		Deal     *DealIn
	}{plain: plain(in), StartsAt: in.startsText(), Today: in.today(), Recent: recent, Deal: in.Deal.inLanguage(in.Language)})
}

// startsText is the meeting's start as a prompt states it.
func (in Input) startsText() string {
	return occurredday.When(occurredday.Moment{At: in.StartsAt, DateOnly: in.StartsDateOnly})
}
