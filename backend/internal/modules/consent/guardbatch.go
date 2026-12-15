// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// The two channel answers a list of contacts needs, for all contacts in a
// fixed number of statements. The contact page's guard answers per contact and
// per purpose; a list cannot afford that.
//
// It reads the same tables with the same rules as the contact page's guard.
// TestTheChannelGuardsAgreeWithTheContactGuard holds the batch to it.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ChannelGuard is the verdict for one channel of one contact.
type ChannelGuard struct {
	// Verdict is allowed, blocked or unknown, as on the contact guard.
	Verdict string
	// ReasonCode is the guard's reason code for the verdict.
	ReasonCode string
}

// ChannelGuards holds a contact's two channels.
type ChannelGuards struct {
	Email, Phone ChannelGuard
}

// ContactChannelGuardsTx answers the email and phone channel for each contact
// the caller may read. A contact the caller may not read is absent. asOf is the
// clock the reply window is measured from. It issues nine statements in four
// exchanges however many contacts it is asked about.
func ContactChannelGuardsTx(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID, asOf time.Time) (map[ids.UUID]ChannelGuards, error) {
	out := map[ids.UUID]ChannelGuards{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	visible, err := auth.VisibleSubset(ctx, tx, "contact", contactIDs)
	if err != nil {
		return nil, err
	}
	var readable []ids.UUID
	for _, id := range contactIDs {
		if visible[id] {
			readable = append(readable, id)
		}
	}
	if len(readable) == 0 {
		return out, nil
	}
	purposes, err := PurposesForGuard(ctx, tx)
	if err != nil {
		return nil, err
	}
	facts, err := readGuardFacts(ctx, tx, readable, purposes, asOf)
	if err != nil {
		return nil, err
	}
	for _, id := range readable {
		if out[id], err = channelGuardsOf(id, purposes, facts); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// channelGuardsOf answers both channels of one contact from the facts read.
func channelGuardsOf(id ids.UUID, purposes []PurposeRow, facts guardFacts) (ChannelGuards, error) {
	guards := ChannelGuards{
		Email: ChannelGuard{Verdict: VerdictUnknown, ReasonCode: ReasonNoConnection},
		Phone: ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonNoCallPath},
	}
	sawEmail := false
	for _, purpose := range purposes {
		var slot *ChannelGuard
		switch purpose.Class {
		case ClassBusinessCorrespondence:
			slot = &guards.Email
		case ClassPhoneOutreach:
			slot = &guards.Phone
		default:
			continue
		}
		guard, err := channelGuardOf(purpose, facts.answers[answerKey{id, purpose.ID}], facts.stopsOf(id), eventGrounds{qualifying: facts.events[id], known: facts.known[id]})
		if err != nil {
			return ChannelGuards{}, err
		}
		// The first email purpose answers, unless a later one blocks.
		if slot == &guards.Email && sawEmail && guard.Verdict != VerdictBlocked {
			continue
		}
		sawEmail = sawEmail || slot == &guards.Email
		*slot = guard
	}
	return guards, nil
}

type answerKey struct {
	contact ids.UUID
	purpose string
}

type recordedAnswer struct {
	state     string
	confirmed bool
}

// guardFacts is everything the verdicts of a list of contacts are made from.
type guardFacts struct {
	answers map[answerKey]recordedAnswer
	// contactStops are the stops held against a contact. addressStops are the
	// stops that reach each live address of a contact, one entry per address.
	contactStops map[ids.UUID][]liveStop
	addressStops map[ids.UUID][][]liveStop
	// events holds the newest qualifying event of a contact inside its own window.
	events map[ids.UUID]bool
	// known holds the contacts the sending member knows personally.
	known map[ids.UUID]bool
}

type contactStopView struct {
	contact []liveStop
	address [][]liveStop
}

func (f guardFacts) stopsOf(id ids.UUID) contactStopView {
	return contactStopView{contact: f.contactStops[id], address: f.addressStops[id]}
}

// readGuardFacts reads the facts in two batches. The second needs the
// addresses and countries of the first.
func readGuardFacts(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID, purposes []PurposeRow, asOf time.Time) (guardFacts, error) {
	facts := guardFacts{
		answers: map[answerKey]recordedAnswer{}, contactStops: map[ids.UUID][]liveStop{},
		addressStops: map[ids.UUID][][]liveStop{}, events: map[ids.UUID]bool{}, known: map[ids.UUID]bool{},
	}
	needEvents := slices.ContainsFunc(purposes, func(p PurposeRow) bool { return p.Class == ClassBusinessCorrespondence })
	addresses := map[ids.UUID][]string{}
	countries := map[ids.UUID]RecipientCountry{}
	first := &pgx.Batch{}
	queueAnswerReads(first, contactIDs, facts.answers, addresses)
	if needEvents {
		queueCountryRead(first, contactIDs, countries)
	}
	if err := tx.SendBatch(ctx, first).Close(); err != nil {
		return guardFacts{}, fmt.Errorf("consent: read the answers of a list of contacts: %w", err)
	}

	second := &pgx.Batch{}
	var every []string
	for _, list := range addresses {
		every = append(every, list...)
	}
	stopRows := queueStopRead(ctx, second, contactIDs, every)
	var events qualifyingBatch
	if needEvents {
		var err error
		if events, err = queueQualifyingEvents(ctx, tx, second, contactIDs, countries, asOf); err != nil {
			return guardFacts{}, err
		}
	}
	if err := tx.SendBatch(ctx, second).Close(); err != nil {
		return guardFacts{}, fmt.Errorf("consent: read the stops of a list of contacts: %w", err)
	}
	for _, contact := range contactIDs {
		facts.events[contact] = events.found[contact]
		facts.known[contact] = events.known[contact]
		facts.contactStops[contact], facts.addressStops[contact] = stopsOfContact(ctx, contact, addresses[contact], *stopRows)
	}
	return facts, nil
}

func queueAnswerReads(batch *pgx.Batch, contactIDs []ids.UUID, answers map[answerKey]recordedAnswer, addresses map[ids.UUID][]string) {
	batch.Queue(`
		SELECT pc.contact_id, pc.purpose_id::text, pc.state,
		       pc.state = 'granted' AND (NOT cp.requires_double_opt_in OR EXISTS (
		         SELECT 1 FROM consent_event ce
		         WHERE ce.contact_id = pc.contact_id AND ce.purpose_id = pc.purpose_id
		           AND ce.new_state = 'granted' AND ce.double_opt_in_confirmed_at IS NOT NULL
		           AND ce.issuance_trigger IS NOT NULL))
		FROM contact_consent pc JOIN consent_purpose cp ON cp.id = pc.purpose_id
		WHERE pc.contact_id = ANY($1)`, contactIDs).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var key answerKey
			var answer recordedAnswer
			if err := rows.Scan(&key.contact, &key.purpose, &answer.state, &answer.confirmed); err != nil {
				return err
			}
			answers[key] = answer
		}
		return nil
	})
	batch.Queue(`SELECT contact_id, email FROM contact_email WHERE contact_id = ANY($1) AND archived_at IS NULL ORDER BY contact_id, id`,
		contactIDs).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var contact ids.UUID
			var email string
			if err := rows.Scan(&contact, &email); err != nil {
				return err
			}
			addresses[contact] = append(addresses[contact], email)
		}
		return nil
	})
}

func queueCountryRead(batch *pgx.Batch, contactIDs []ids.UUID, countries map[ids.UUID]RecipientCountry) {
	batch.Queue(contactCountrySQL(`c.id = ANY($1)`), contactIDs).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var id ids.UUID
			var own, employer *string
			if err := rows.Scan(&id, &own, &employer); err != nil {
				return err
			}
			countries[id] = contactCountryOf(own, employer)
		}
		return nil
	})
}

type stopRow struct {
	id, kind      string
	contact       *ids.UUID
	address, hash *string
	purpose       *ids.UUID
	recordedAt    time.Time
}

// queueStopRead queues the live stops held against the contacts or against
// any of their addresses. The rows are in the returned slice once the batch ran.
func queueStopRead(ctx context.Context, batch *pgx.Batch, contactIDs []ids.UUID, addresses []string) *[]stopRow {
	var stopRows []stopRow
	lowered, hashes := storekit.StopAddressArgs(ctx, addresses...)
	batch.Queue(`
		SELECT s.id::text, s.contact_id, s.address, s.address_hash, s.kind, s.purpose_id, s.recorded_at
		FROM communication_suppression s
		WHERE s.revoked_at IS NULL
		  AND (s.contact_id = ANY($1) OR `+storekit.StopOnAddressesSQL("s", "$2", "$3")+`)`,
		contactIDs, lowered, hashes).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var r stopRow
			if err := rows.Scan(&r.id, &r.contact, &r.address, &r.hash, &r.kind, &r.purpose, &r.recordedAt); err != nil {
				return err
			}
			stopRows = append(stopRows, r)
		}
		return nil
	})
	return &stopRows
}

// stopsOfContact sorts the stop rows into those held against the contact and,
// per live address, those that reach that address.
func stopsOfContact(ctx context.Context, contact ids.UUID, emails []string, stopRows []stopRow) ([]liveStop, [][]liveStop) {
	var held []stopRowView
	for _, r := range stopRows {
		if r.contact != nil && *r.contact == contact {
			held = append(held, stopRowView{r.id, r.kind, r.purpose, r.recordedAt})
		}
	}
	var perAddress [][]liveStop
	for _, email := range emails {
		lo, ha := storekit.StopAddressArgs(ctx, email)
		var reach []stopRowView
		for _, r := range stopRows {
			if (r.address != nil && slices.Contains(lo, strings.ToLower(*r.address))) || (r.hash != nil && slices.Contains(ha, *r.hash)) {
				reach = append(reach, stopRowView{r.id, r.kind, r.purpose, r.recordedAt})
			}
		}
		perAddress = append(perAddress, groupStops(reach))
	}
	return groupStops(held), perAddress
}

type stopRowView struct {
	id, kind   string
	purpose    *ids.UUID
	recordedAt time.Time
}

// groupStops folds rows to one stop per kind and purpose, as liveSuppression does.
func groupStops(rows []stopRowView) []liveStop {
	type key struct {
		kind    string
		purpose ids.UUID
		has     bool
	}
	type grouped struct {
		revisions []string
		at        time.Time
	}
	groups := map[key]*grouped{}
	var order []key
	for _, r := range rows {
		k := key{kind: r.kind}
		if r.purpose != nil {
			k.purpose, k.has = *r.purpose, true
		}
		g := groups[k]
		if g == nil {
			g = &grouped{}
			groups[k] = g
			order = append(order, k)
		}
		g.revisions = append(g.revisions, r.id)
		if r.recordedAt.After(g.at) {
			g.at = r.recordedAt
		}
	}
	out := make([]liveStop, 0, len(order))
	for _, k := range order {
		g := groups[k]
		slices.Sort(g.revisions)
		stop := liveStop{Revision: strings.Join(g.revisions, ","), Kind: reasonForSuppressionKind(k.kind), RecordedAt: g.at}
		if k.has {
			p := k.purpose
			stop.PurposeID = &p
		}
		out = append(out, stop)
	}
	return out
}

// eventGrounds is what implies correspondence is lawful for one contact: an
// event inside the reply window, and the sending member's own mark.
type eventGrounds struct{ qualifying, known bool }

// channelGuardOf is the verdict of one purpose from the facts read in a batch.
func channelGuardOf(purpose PurposeRow, answer recordedAnswer, stops contactStopView, grounds eventGrounds) (ChannelGuard, error) {
	if answer.state == string(StateWithdrawn) {
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonObjection}, nil
	}
	stop, binds, err := stopBindingContact(stops.contact, stops.address, purpose)
	if err != nil {
		return ChannelGuard{}, err
	}
	if binds {
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: suppressionReasonCode(stop.Kind)}, nil
	}
	switch purpose.Class {
	case ClassPhoneOutreach:
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonNoCallPath}, nil
	case ClassBusinessCorrespondence:
		switch {
		case answer.confirmed:
			return ChannelGuard{Verdict: VerdictAllowed, ReasonCode: ReasonSaidWeMayWrite}, nil
		case answer.state == string(StateGranted) && purpose.RequiresDOI:
			return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonUnconfirmedDOI}, nil
		case grounds.known:
			return ChannelGuard{Verdict: VerdictAllowed, ReasonCode: ReasonKnownPersonally}, nil
		case grounds.qualifying:
			return ChannelGuard{Verdict: VerdictAllowed, ReasonCode: ReasonQualifyingEvent}, nil
		}
	}
	return ChannelGuard{Verdict: VerdictUnknown, ReasonCode: ReasonNoConnection}, nil
}
