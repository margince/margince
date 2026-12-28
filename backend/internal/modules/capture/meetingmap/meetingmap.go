// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package meetingmap is the pure calendar-event → meeting-activity mapping: no
// provider handle, no I/O. It is the calendar analogue of capture/mailmap — the
// test-guarded surface a calendar connector's Sync and Normalize compose, so the
// classification (all-internal skip, a cancelled meeting CLOSED rather than
// dropped, booked rooms are not guests) and the field mapping are proven by
// fixtures rather than by a live calendar. What each event settles as, and why,
// is settlement.go beside this.
//
// It lived inside the gcal package while gcal was the only calendar connector,
// which is what ADR-0054 §3 asks for — flat by default, grow a subpackage when a
// second concrete caller appears. The Microsoft 365 calendar connector is that
// second caller, and these rules are not Google's: whether a booked room counts
// as a guest, whether a meeting with no outside party is worth logging, and
// which addresses the writer judges against the workspace's own domains are
// answers about MEETINGS. Two copies would be two answers, and they would
// diverge on the case that matters — the one where a workspace's own colleagues
// silently become visible as customer touches.
//
// Each connector still owns its own decode: Google and Microsoft describe the
// same meeting with different JSON, and Event is where the two agree.
package meetingmap

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/credentialmask"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// MaxBodyLen caps the stored meeting body — the timeline needs a legible
// summary of who/what, not a multi-kilobyte agenda paste. Exported because a
// connector's own fixtures assert against the cap, and a second literal in a
// test is a second answer to the same question.
const MaxBodyLen = 8000

// Meeting is the classified result of reading one event against the connected
// account's owner. The owner's own domain gives the internal floor; the
// workspace's registered domains (CAP-DDL-1) are the authority and are applied
// by the writer, over the full party set this reports.
type Meeting struct {
	id string
	// icalUID is the series this occurrence belongs to, as the provider stated
	// it. Empty when none was stated, and then the meeting carries no
	// cross-provider identity and dedupes on the natural key alone, exactly as
	// it did before.
	icalUID         string
	subject         string
	body            string
	agenda          string
	masked          bool
	occurredAt      time.Time
	seriesSlot      time.Time
	allDay          bool
	durationSeconds *int
	private         bool
	cancelled       bool
	removed         bool
	hasExternal     bool // any party outside the OWNER's own domain; the sink judges the rest
	partiesHidden   bool
	ownerDomain     string
	ownerAddress    string
	ownerResponse   string
	addresses       []string
	participants    connector.Parties
	notes           []capture.MeetingDocument
	notesListed     bool
}

// Classify applies the meeting rules to one decoded event against the account
// owner (whose domain marks "internal"). Pure — the caller has already decoded
// the bytes — so the whole mapping is fixture-provable.
func Classify(ev Event, owner string) Meeting {
	ownerAddress := correspondence.Fold(ev.OwnerAddress)
	if ownerAddress == "" {
		ownerAddress = correspondence.Fold(owner)
	}

	ownerDom := domainOf(owner)
	attendeeEmails, external := classifyAttendees(ev.Attendees, ownerDom)
	organizerDom := domainOf(ev.Organizer.Email)
	body, masked := buildBody(ev, attendeeEmails)

	return Meeting{
		id:              strings.TrimSpace(ev.ID),
		icalUID:         strings.TrimSpace(ev.ICalUID),
		subject:         strings.TrimSpace(ev.Subject),
		body:            body,
		agenda:          agendaFingerprint(ev.Description),
		masked:          masked,
		occurredAt:      ev.StartsAt,
		seriesSlot:      ev.SeriesSlot,
		allDay:          ev.AllDay,
		durationSeconds: eventDuration(ev),
		private:         ev.Private,
		cancelled:       ev.Cancelled,
		removed:         ev.Removed,
		// The organizer counts as a party: an externally-organized meeting is a
		// customer touch even when the owner is the only listed attendee.
		//
		// An organizer whose address has no parseable domain counts as EXTERNAL,
		// the same rule classifyAttendees applies below: unknown is not
		// internal. Reading it as internal instead would drop a real
		// multi-party meeting on the strength of a malformed address.
		hasExternal:   external > 0 || organizerIsExternal(ev.Organizer.Email, organizerDom, ownerDom),
		partiesHidden: ev.PartiesHidden,
		ownerDomain:   ownerDom,
		ownerAddress:  ownerAddress,
		ownerResponse: ev.OwnerResponse,
		addresses:     eventAddresses(ev, owner),
		participants:  meetingParties(ev, ownerAddress),
		notes:         NotesDocuments(ev, owner),
		// Only an owner who could find notes on the event may say it has none.
		notesListed: ev.ListsDocuments && organizedInHouse(ev.Organizer.Email, owner),
	}
}

// Participants are the organizer and attendees as structured rows, with the
// count the cap was applied to — read by the replay pass that recovers meetings
// captured before participants were recorded. A pass that sees none of them
// still has to know whether the event named two hundred.
func (m Meeting) Participants() connector.Parties { return m.participants }

// meetingParties returns the organizer and attendees as participant rows,
// the account owner included when the provider lists them.
//
// The owner's own role is the evidence that they take part, and capture binds
// that row to their seat. A calendar that only holds a copy of somebody else's
// meeting names them nowhere here. The sink's directional row for the owner
// records only whose calendar the event came from.
//
// Organizer wins over attendee when the same address holds both, which is the
// common case for a meeting somebody scheduled and then attended: organizing is
// the stronger statement about their part in it.
func meetingParties(ev Event, owner string) connector.Parties {
	seen := map[string]int{}

	var out []connector.MessageParticipant
	add := func(actor Actor, role string) {
		address := correspondence.Fold(actor.Email)
		if at, listed := seen[address]; listed {
			// An organizer listed again as an attendee answers there.
			if out[at].Response == "" {
				out[at].Response = actor.Response
			}
			return
		}
		if address == "" {
			return
		}
		seen[address] = len(out)
		out = append(out, connector.MessageParticipant{
			Email: address, Role: role, DisplayName: strings.TrimSpace(actor.Name), Response: actor.Response,
		})
	}
	add(ev.Organizer, connector.ParticipantRoleOrganizer)
	for _, a := range ev.Attendees {
		if a.Room {
			continue
		}
		add(a, connector.ParticipantRoleAttendee)
	}

	if address := correspondence.Fold(owner); address != "" && ev.OwnerResponse != "" {
		if at, listed := seen[address]; listed {
			out[at].Response = ev.OwnerResponse
		}
	}

	return connector.CapParticipants(out)
}

// ID is the provider's event id — the idempotency source id a calendar
// connector keys on (ACT-DDL-1: capture key is the event id per workspace).
func (m Meeting) ID() string { return m.id }

// ToRecord builds the provenance-stamped meeting activity for connectorName.
// The organizer and attendees are folded into a compact header on the body —
// the activity schema has no participant column, and the timeline needs to show
// who the meeting was with (the same shape mailmap uses for From/To).
// Addresses carry every party so the ONE Sink's RC-2 personal-mail gate covers
// calendar exactly as it covers mail.
// The attendee list is attested as the provider's own: it is read back from the
// calendar over the authenticated connection of a seat that is on the event, not
// parsed out of a header a sender typed. That is what lets capture bind an
// invited colleague's user_id, which the mail rule refuses for a Cc line.
// connectorName comes from the registry that ran this connector, so no record
// can claim the attestation by describing itself.
func (m Meeting) ToRecord(connectorName string, raw []byte) connector.NormalizedRecord {
	var answer *connector.CalendarAnswer
	if m.ownerResponse != "" {
		answer = &connector.CalendarAnswer{Address: m.ownerAddress, Response: m.ownerResponse}
	}

	return connector.NormalizedRecord{
		EntityType:     datasource.EntityActivity,
		CalendarAnswer: answer,
		NaturalKey:     connector.NaturalKey{SourceSystem: connectorName, SourceID: m.id},
		Fields: capture.ActivityFields{
			Kind:            "meeting",
			ProviderPrivate: m.private,
			Subject:         m.subject,
			Body:            m.body,
			// The sink adds a mask of the subject to this.
			CredentialsMasked: m.masked,
			AgendaFingerprint: m.agenda,
			OccurredAt:        m.occurredAt,
			DateOnly:          m.allDay,
			DurationSeconds:   m.durationSeconds,
			// A meeting is not directional (no inbound/outbound sender).
			Direction:              "",
			MeetingDocuments:       m.notes,
			MeetingDocumentsListed: m.notesListed,
		},
		// This calendar's own id for its copy, so its import row can resolve a
		// later tombstone that carries nothing else.
		ProviderMessageID: m.id,
		Source:            connectorName + ":" + m.id,
		CapturedBy:        "connector:" + connectorName,
		Raw:               raw,
		// What this meeting is called on EVERY calendar, as distinct from the
		// natural key above, which is only what THIS provider numbered it. Two
		// colleagues on the same meeting sync two different event ids for it, so
		// without this the same meeting lands twice.
		//
		// Empty when the provider stated no UID, and then the meeting dedupes on
		// the natural key alone exactly as it did before.
		CrossDoorIdentity: m.crossDoorIdentity(),
		Participants:      m.participants.Participants,
		WithheldParties:   m.participants.Withheld,
		Addresses:         m.addresses,
		OwnerDomainOnly:   m.ownerDomainOnly(),
		PartiesIncomplete: m.partiesHidden,
	}.WithProviderAttestedParticipants(true)
}

// ownerDomainOnly is the owner's domain when no party is outside it, else "".
func (m Meeting) ownerDomainOnly() string {
	if m.hasExternal || m.partiesHidden {
		return ""
	}
	return m.ownerDomain
}

// organizerIsExternal reports whether the organizer is a party outside the
// owner's own domain. An empty address names nobody; a nonempty one whose
// domain will not parse is external, because unknown is not internal.
func organizerIsExternal(address, organizerDom, ownerDom string) bool {
	if strings.TrimSpace(address) == "" {
		return false
	}
	return organizerDom == "" || ownerDom == "" || organizerDom != ownerDom
}

// classifyAttendees returns the attendee emails (for the body header,
// order-preserving) and the count of attendees whose domain differs from the
// owner's — the external signal behind the all-internal skip. An attendee with
// no parseable domain is treated as external (unknown ≠ internal): capturing a
// possibly-external touch beats silently dropping it. A booked room is not an
// attendee at all.
func classifyAttendees(attendees []Actor, ownerDom string) (emails []string, external int) {
	for _, a := range attendees {
		email := strings.TrimSpace(a.Email)
		if email == "" || a.Room {
			continue
		}
		emails = append(emails, email)
		if dom := domainOf(email); dom == "" || ownerDom == "" || dom != ownerDom {
			external++
		}
	}
	return emails, external
}

// buildBody folds the organizer, the attendee list, and the event description
// into the stored meeting body, bounded to a legible excerpt. Credentials are
// masked before the cut, so a key the cut would split is still found whole.
// masked says the mask changed the body.
func buildBody(ev Event, attendeeEmails []string) (body string, masked bool) {
	header := calendarevent.OrganizerLabel + orDash(strings.TrimSpace(ev.Organizer.Email))
	if len(attendeeEmails) > 0 {
		header += "\nAttendees: " + strings.Join(attendeeEmails, ", ")
	}
	body = header
	if desc := descriptionText(ev.Description); desc != "" {
		body = header + "\n\n" + desc
	}
	maskedBody := credentialmask.MaskText(body)
	return textcut.BytesMarked(maskedBody, MaxBodyLen, "…"), maskedBody != body
}

// domainOf returns the lowercased domain part of an address, or "" if it
// carries no "@". It splits at the LAST "@" so a quoted local part containing
// one still yields the domain.
func domainOf(addr string) string {
	addr = correspondence.Fold(addr)
	if idx := strings.LastIndex(addr, "@"); idx >= 0 {
		return addr[idx+1:]
	}
	return ""
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// eventAddresses returns every address the event names — organizer, attendees
// and the connected owner — lowercased, deduplicated, order preserved. The
// owner is included because the internal decision is taken against the
// workspace's registered domains rather than against the owner, and a workspace
// that has not registered its own domain should not have that asserted on its
// behalf here.
func eventAddresses(ev Event, owner string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(address string) {
		address = correspondence.Fold(address)
		if address == "" || seen[address] {
			return
		}
		seen[address] = true
		out = append(out, address)
	}
	add(ev.Organizer.Email)
	for _, a := range ev.Attendees {
		if a.Room {
			continue
		}
		add(a.Email)
	}
	add(owner)
	return out
}

// Decode turns one provider's raw event bytes into the neutral Event. Each
// calendar connector supplies its own; it is the only part of reading an event
// that is genuinely the vendor's.
//
// The owner travels in because one field cannot be read without it: the RSVP
// this event carries belongs to a particular attendee, and which of them is the
// connected account is a question only the caller can answer.
type Decode func(raw []byte, owner string) (Event, error)

// CaptureOne parses, drops, cancels, or upserts ONE raw event: the whole of
// what happens to a single event, for whichever calendar decoded it.
//
// A parse failure or a drop (no id, or a solo block) is a no-op. Only a real
// Sink write fault returns an error, which stops the pull. A package function
// rather than a method, so a pull holds no shared state.
//
// An organizer cancellation reaches the sink as a CANCELLATION rather than
// as nothing. The event was capturable once — that is exactly the case where a
// meeting is sitting on somebody's schedule — and this is the only pull that
// will ever mention it again, because the provider stops listing an event once
// it is off. Dropping it here is what left a cancelled meeting reading as booked
// for good.
func CaptureOne(ctx context.Context, raw []byte, sink connector.Sink, owner, connectorName string, decode Decode) error {
	ev, err := decode(raw, owner)
	if err != nil {
		countEvent(ctx, connectorName, "", OutcomeUnreadable)
		return nil //nolint:nilerr // a single unparseable event is a skip, not a fatal pull error (mirrors the mail connectors)
	}
	m := Classify(ev, owner)
	// Every settlement is named, and an unnamed one is an ERROR rather than a
	// write. This type exists to tell "write it" apart from "do not", so falling
	// through to the upsert is the one wrong direction to fail in: a settlement
	// added later and not handled here would put the event on the timeline as a
	// booked meeting, which is precisely the row this path was written to stop.
	reason, settlement := m.Settle()
	switch settlement {
	case SettleDrop:
		countEvent(ctx, connectorName, m.id, "dropped_"+reason.Label())
		return nil
	case SettleCancel, SettleRemove:
		return cancelCaptured(ctx, sink, m, connectorName, reason)
	case SettleCapture:
		_, err := sink.Upsert(ctx, m.ToRecord(connectorName, raw))
		return settleWrite(ctx, connectorName, m.id, OutcomeCaptured, err)
	default:
		return fmt.Errorf("meetingmap: %s settled as %d, which nothing here handles", m.ID(), settlement)
	}
}

// cancelCaptured marks a meeting this workspace already captured as cancelled.
//
// A Sink that cannot cancel is not a fault. The interface is optional by
// design (connector.MeetingCanceller), so a fixture or a future sink that
// implements only Upsert behaves exactly as this package did before: the event
// is dropped. Silently, because there is nothing for an operator to fix — a
// sink without the verb was never going to record the cancellation.
//
// The cancellation is stamped with the meeting's own START, not with now(). A
// pull that runs days later would otherwise record the meeting as having been
// called off at the moment we noticed, and every question about when bookings
// fell through would answer with the sync schedule instead of the calendar.
func cancelCaptured(ctx context.Context, sink connector.Sink, m Meeting, connectorName string, reason Reason) error {
	if m.removed {
		remover, ok := sink.(connector.MeetingRemover)
		if !ok {
			countEvent(ctx, connectorName, m.id, OutcomeCancelUnsupported)
			return nil
		}
		return settleWrite(ctx, connectorName, m.id, reason.Label(), remover.RemoveCalendarMeeting(ctx, connector.NaturalKey{SourceSystem: connectorName, SourceID: m.id}, m.crossDoorIdentity(), m.occurredAt))
	}

	key := connector.NaturalKey{SourceSystem: connectorName, SourceID: m.id}
	var err error
	// The identity travels too where the sink can use it: an event matched onto
	// an imported meeting left no row under its own key, and the identity is
	// the only thing that still names that meeting.
	if identified, ok := sink.(connector.IdentifiedMeetingCanceller); ok {
		err = identified.CancelIdentifiedMeeting(ctx, key, m.crossDoorIdentity(), m.occurredAt)
	} else if canceller, ok := sink.(connector.MeetingCanceller); ok {
		err = canceller.CancelMeeting(ctx, key, m.occurredAt)
	} else {
		countEvent(ctx, connectorName, m.id, OutcomeCancelUnsupported)
		return nil
	}
	return settleWrite(ctx, connectorName, m.id, reason.Label(), err)
}

// NormalizeOne maps ONE raw event to its meeting activity, reporting a
// deliberate drop as an ErrSkip-wrapped refusal. Pure — the test-guarded
// surface a connector's Normalize composes. The sink, not this, judges internal.
func NormalizeOne(raw []byte, owner, connectorName string, decode Decode) ([]connector.NormalizedRecord, error) {
	ev, err := decode(raw, owner)
	if err != nil {
		return nil, err
	}
	m := Classify(ev, owner)
	if reason, drop := m.SkipReason(); drop {
		return nil, fmt.Errorf("%s: dropping %s (%s): %w", connectorName, m.ID(), reason, connector.ErrSkip)
	}
	return []connector.NormalizedRecord{m.ToRecord(connectorName, raw)}, nil
}

// ParticipantsOf reads the organizer and attendees out of one stored event
// resource — the calendar twin of mailmap.ParticipantsOf, for the replay pass
// that recovers meetings captured before participants were recorded.
func ParticipantsOf(raw []byte, owner string, decode Decode) (connector.Parties, error) {
	ev, err := decode(raw, owner)
	if err != nil {
		return connector.Parties{}, err
	}
	return Classify(ev, owner).Participants(), nil
}

// SettlementOf answers what one STORED event resource settles as, for the
// backfill that closes meetings captured before the RSVP was read.
//
// It is Settle over a stored original rather than a live pull, and it exists so
// that pass asks the SAME question live capture asks. A backfill that re-derived
// "is this meeting off" from the payload itself would be a second answer to a
// question this package already owns, and the two would part company the first
// time a provider changed how it says no.
func SettlementOf(raw []byte, owner string, decode Decode) (Settlement, error) {
	ev, err := decode(raw, owner)
	if err != nil {
		return SettleDrop, err
	}
	_, settlement := Classify(ev, owner).Settle()
	return settlement, nil
}
