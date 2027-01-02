// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// What a close-date correction IS, and the seams the composition root fills to
// raise one: the staged payload a human weighs, the kind it is staged under, and
// the readers that let the nightly sweep ask the approvals engine what it has
// already proposed and what a human has already refused.
//
// This lives apart from the sweep because the shape outlives any one pass: the
// confirm effect unmarshals this payload, the queue renders it, and the
// rejection memory compares it against what the sweep wants to raise tonight.
// The sweep is one caller of it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CloseDateCorrectionKind is the approvals staging kind the 🟡/🔻 tiers
// surface through; its decision grant lives in the approvals module and
// its confirm effect is injected at the composition root.
const CloseDateCorrectionKind = "close_date_correction"

// CorrectionPolicy answers whether one deal's owner has left close-date
// hygiene to the sweep, or asked to be left alone.
//
// The seam the composition root fills, because a module never imports a
// sibling: the answer lives in the approvals module's autonomy table, and this
// module only needs the verdict.
//
// The default is that the sweep corrects. It is a change a rep can put back
// from their own morning, and the alternative — a card asking them to confirm
// a date the machine had already computed — expired into silence when nobody
// answered it, leaving the deal on a guess with nothing saying so.
type CorrectionPolicy interface {
	// CorrectsWithoutAsking reads in tx whether owner has left close-date
	// corrections to the sweep.
	CorrectsWithoutAsking(ctx context.Context, tx pgx.Tx, owner ids.UUID) (bool, error)
	// ActForOwner binds the owner's agent, the principal a correction on the
	// owner's deal writes as.
	ActForOwner(owner ids.UUID) OwnerAuthorityTx
	// LikelyThreshold is the probability from which a deal counts in the
	// Likely forecast, read once per page of the pass.
	LikelyThreshold(ctx context.Context) (int, error)
}

// QuietReviewReader reads one deal's correspondence UNDER ITS OWNER'S OWN
// AUTHORITY, and that principal is the whole security argument for the
// gone-quiet review.
//
// The sweep runs as a system principal, which auth.Require passes
// unconditionally and which no row scope bounds. A counterparty resolved under
// it is resolvable whoever they are — and the review writes that name into
// proposed_change, where anyone holding deal:update on the target reads it
// later. An unbounded read frozen into a stored payload is a disclosure no
// read-side gate can undo, so the read runs as the contact the card is for: the
// deal's owner, resolved per deal.
//
// The composition root fills this because resolving an authority means reading
// app_user, which this module may not do.
//
// Best-effort by contract. A deal with no owner, or one whose owner is no
// longer live, yields no facts and the review falls back to a reason carrying
// no name. Absence of authority is denial rather than empty permission, and a
// deal's date hygiene is not a reason to fail the pass.
type QuietReviewReader interface {
	ReadForOwner(ctx context.Context, dealID ids.DealID) (QuietFacts, QuietNames, error)
}

// CloseDateCorrection is the staged proposed_change payload: everything
// a human needs to confirm (or edit) the replacement date, and the
// confirm effect needs to apply it.
type CloseDateCorrection struct {
	DealID ids.DealID `json:"deal_id"`
	// ExpectedCloseDate is the proposed date, date-only wire form.
	ExpectedCloseDate string          `json:"expected_close_date"`
	PreviousCloseDate *string         `json:"previous_close_date"`
	Flags             []CloseDateFlag `json:"flags"`
	// Basis is the plain-language derivation of the proposed date — the
	// "no mystery number" duty (P6) applied to a guess.
	Basis string `json:"basis"`
	// RemainingOpenStages is how far the deal still has to go: the count of open
	// stages at or beyond the one it sits in. It is what the guessed date is
	// computed from, and it is the only part of the question that holds still
	// from one night to the next — see SameQuestionAs.
	//
	// The approvals card never shows it: the kind declares its editable and its
	// displayed fields explicitly, and this is in neither list.
	RemainingOpenStages string `json:"remaining_open_stages"`
	// Asking is WHICH question this card puts — "is this date right" or "is this
	// deal still alive". They reach a rep as one approval kind, and they can meet
	// at the same deal, the same stage count and the same date, so without this a
	// refusal of one buries the other. A rep who says a date is fine has not said
	// the deal is still alive.
	Asking string `json:"asking"`
}

// The two questions a close-date card puts.
const (
	// AskingIsThisDateRight is the 🟡 confirm: the deal claims a date the sweep
	// does not believe, and here is a better one.
	AskingIsThisDateRight = "is_this_date_right"
	// AskingIsThisDealAlive is the 🔻 review: the deal has gone quiet, and its
	// win chance carries the quiet effect while somebody says whether it is real.
	AskingIsThisDealAlive = "is_this_deal_alive"
)

// StagesRemaining renders the stage distance in the form the payload carries.
// It reads StagesToGo rather than the raw count so the memory's key and the
// date's derivation clamp identically.
func StagesRemaining(openStages int) string {
	return strconv.Itoa(StagesToGo(openStages))
}

// RefusalProbe is tonight's proposed correction plus the date the deal actually
// stands at, which together decide whether a human has already answered it.
type RefusalProbe struct {
	// RemainingOpenStages is the deal's distance from the end, spelled as the
	// payload spells it so the comparison is against what was really stored.
	RemainingOpenStages string
	// Asking is which question this card puts.
	Asking string
	// StandingCloseDate is the date on the deal right now, before this pass
	// writes anything. It is not compared against another probe's — it is
	// compared against what the REFUSED proposal wanted to put there, which is
	// how "the rep has since set their own date" is recognised.
	StandingCloseDate string
}

// ProbeFor reads tonight's proposal, and the date the deal currently holds, into
// the question it asks.
func ProbeFor(proposal CloseDateCorrection, standing *time.Time) RefusalProbe {
	return RefusalProbe{
		RemainingOpenStages: proposal.RemainingOpenStages,
		Asking:              proposal.Asking,
		StandingCloseDate:   standingDate(standing),
	}
}

// standingNoDate is a deal holding no close date at all — a real case, the
// `missing` flag exists for it. It cannot collide with a real date, every one of
// which is formatted YYYY-MM-DD.
const standingNoDate = "none"

func standingDate(current *time.Time) string {
	if current == nil {
		return standingNoDate
	}
	return current.Format(time.DateOnly)
}

// UnmarshalCloseDateCorrection decodes a staged (possibly human-edited)
// proposal back into the typed form the confirm effect applies.
func UnmarshalCloseDateCorrection(raw json.RawMessage) (CloseDateCorrection, error) {
	var c CloseDateCorrection
	if err := json.Unmarshal(raw, &c); err != nil {
		return CloseDateCorrection{}, fmt.Errorf("close_date_correction payload: %w", err)
	}
	if c.DealID.IsZero() {
		return CloseDateCorrection{}, errors.New("close_date_correction payload names no deal")
	}
	if _, err := time.Parse(time.DateOnly, c.ExpectedCloseDate); err != nil {
		return CloseDateCorrection{}, fmt.Errorf("close_date_correction payload date: %w", err)
	}
	return c, nil
}

// BuyerProgressReader answers whether the customer moved a deal after an
// instant. Compose fills it: this module may not query mail and meetings.
type BuyerProgressReader interface {
	CustomerMovedSince(ctx context.Context, tx pgx.Tx, dealID ids.DealID, since, now time.Time) (bool, error)
}
