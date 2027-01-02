// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// droppedNoOwner is the outcome when the owner left between the read and the
// write: nobody is there to act for.
const droppedNoOwner = "dropped:no_owner"

// recordedAction is one action as the deal's receipt keeps it. The next
// verdict reads kind and outcome back as its prior.
type recordedAction struct {
	Kind       string   `json:"kind"`
	Outcome    string   `json:"outcome"`
	Confidence float64  `json:"confidence"`
	Reason     string   `json:"reason"`
	Cited      []string `json:"cited_activity_ids"`
	// Unplaced is the messages the owner may place on a deal from the card.
	Unplaced []dealverdict.Unplaced `json:"unplaced,omitempty"`
	// BlockedStage names the stage that asks for nothing, for a move dropped on it.
	BlockedStage string `json:"blocked_stage,omitempty"`
}

func blockedStage(in dealverdict.Input, d dealverdict.Decision) string {
	if d.Outcome != dealverdict.DroppedNoExitCriteria {
		return ""
	}
	name, _ := dealverdict.BlockingStage(in, d.Action.StageID)
	return name
}

// judge reads one deal, asks the model, applies what the rules let through
// and records the verdict. A deal with every switch off or no readable
// activity is recorded without a model call.
func (p dealVerdictPass) judge(ctx context.Context, c verdictCandidate, night verdictNight) error {
	var read dealVerdictRead
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		var err error
		if read, err = readDealVerdict(ctx, tx, c.deal, c.prior, night.today, p.now()); err != nil {
			return err
		}
		read.sources, err = readVerdictSources(ctx, tx, c, read, night.mailRead)
		return err
	})
	if err != nil {
		return err
	}
	read.state.SwitchedOn = c.switched
	if !anySwitchOn(c.switched) {
		read.sources = nil
		return p.record(ctx, c, read, nil, read.checksum, verdictSkippedSwitchOff)
	}
	if len(read.in.Activities) == 0 {
		return p.record(ctx, c, read, nil, read.checksum, verdictSkippedNoEvidence)
	}
	about := ai.WithSubject(ctx, ids.From[ids.DealKind](c.deal).Ref(), "")
	resp, err := ai.Ask(about, p.brain, dealverdict.Request(read.in, night.lang), dealverdict.Validator(read.in))
	if err != nil {
		return err
	}
	payload, err := dealverdict.Parse(resp.Text, read.in)
	if err != nil {
		return fmt.Errorf("compose: the deal verdict answer: %w", err)
	}
	decisions, judged, err := p.decide(ctx, c.deal, read, payload, night.at)
	if err != nil {
		return err
	}
	read.scopes = judged
	assessed, err := p.apply(ctx, c, read, decisions)
	if err != nil {
		return err
	}
	return p.record(ctx, c, read, decisions, assessed, "")
}

func anySwitchOn(switched map[string]bool) bool {
	for _, on := range switched {
		if on {
			return true
		}
	}
	return false
}

// txRates reads conversion rates in one transaction for the rules.
type txRates struct {
	ctx   context.Context
	tx    pgx.Tx
	rates *deals.FXRates
}

func (r txRates) For(currency string) (deals.FXRate, bool, error) {
	return r.rates.For(r.ctx, r.tx, currency)
}

// decide runs the rules over the model's answer, then asks which deal the words
// of each surviving change are about. It answers what those were weighed against.
func (p dealVerdictPass) decide(
	ctx context.Context, deal ids.UUID, read dealVerdictRead, payload dealverdict.Payload, at time.Time,
) ([]dealverdict.Decision, map[string]string, error) {
	var decisions []dealverdict.Decision
	err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		base, err := identity.BaseCurrencyOf(ctx, tx)
		if err != nil {
			return err
		}
		decisions, err = dealverdict.Decide(read.in, read.state, payload,
			txRates{ctx: ctx, tx: tx, rates: deals.NewFXRates(base, at)})
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	if left := dealverdict.LeftOutMove(read.in, read.state); left != nil {
		decisions = append(decisions, *left)
	}
	return p.confirmScope(ctx, deal, read.state, decisions)
}

// apply writes the changes the rules let through, as the owner's agent, and
// answers the checksum the verdict counts as assessed. After a write that is
// the checksum the write left. Otherwise it is the one read before the model
// call, so evidence that moved since the read leaves the deal due.
func (p dealVerdictPass) apply(
	ctx context.Context, c verdictCandidate, read dealVerdictRead, decisions []dealverdict.Decision,
) (string, error) {
	var changes []deals.VerdictChange
	var at []int
	for i, decision := range decisions {
		if decision.Change != nil {
			changes = append(changes, *decision.Change)
			at = append(at, i)
		}
	}
	if len(changes) == 0 {
		return read.checksum, nil
	}
	outcomes, written, err := p.applyAsOwner(ctx, c, read, changes)
	if err != nil {
		return "", err
	}
	for i, outcome := range outcomes {
		decisions[at[i]].Outcome = outcome
	}
	if written == "" {
		return read.checksum, nil
	}
	return written, nil
}

// applyAsOwner writes as the owner's agent, bound only in the write's own
// transaction. An owner who left by then drops every change as no owner.
func (p dealVerdictPass) applyAsOwner(
	ctx context.Context, c verdictCandidate, read dealVerdictRead, changes []deals.VerdictChange,
) ([]string, string, error) {
	bind := agentForTx(p.users, c.owner, marginceActorID)
	var ownerLeft bool
	var written string
	result, err := p.deals.ApplyVerdict(ctx, deals.VerdictInput{
		DealID: ids.From[ids.DealKind](c.deal), Owner: c.owner, Seen: read.state.Seen, Changes: changes,
		Allowed: func(ctx context.Context, tx pgx.Tx, correction string) (bool, error) {
			mode, err := approvals.AutoApplyModeTx(ctx, tx, c.owner, deals.VerdictSwitch(correction))
			return mode == approvals.ModeAuto, err
		},
		EvidenceHolds: func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return verdictEvidenceHolds(ctx, tx, c, read, changes)
		},
		Record: func(ctx context.Context, tx pgx.Tx, applied []deals.VerdictChange) (ids.UUID, error) {
			note, err := p.recordOnTimeline(ctx, tx, c, read, applied)
			if err != nil {
				return ids.Nil, err
			}
			return note, tx.QueryRow(ctx, `SELECT `+dealVerdictChecksumSQL()+` FROM deal d WHERE d.id = $1`, c.deal).
				Scan(&written)
		},
		AsOwner: func(ctx context.Context, tx pgx.Tx) (context.Context, error) {
			actor, err := bind(ctx, tx)
			ownerLeft = errors.Is(err, apperrors.ErrNotFound)
			return actor, err
		},
	})
	if ownerLeft {
		for i := range result.Outcomes {
			result.Outcomes[i] = droppedNoOwner
		}
	}
	return result.Outcomes, written, err
}

// recordOnTimeline writes one note for the night's changes on the deal. Its
// origin keeps it out of every recency clock and out of the next verdict.
func (p dealVerdictPass) recordOnTimeline(
	ctx context.Context, tx pgx.Tx, c verdictCandidate, read dealVerdictRead, applied []deals.VerdictChange,
) (ids.UUID, error) {
	subject := systemtext.Literal("deal.updated")
	lines := make([]string, 0, len(applied))
	var components []*systemtext.Component
	offset := 0
	for _, change := range applied {
		prefix := verdictChangeLine(change, read.state.Seen) + ": "
		basis := fmt.Sprint(change.Evidence["basis"])
		lines = append(lines, prefix+basis)
		components = append(components, systemtext.Sentence("deal.verdict_basis", systemtext.Nested(verdictChangeComponent(change, read.state.Seen)), systemtext.Excerpt(offset+utf8.RuneCountInString(prefix), utf8.RuneCountInString(basis))))
		offset += utf8.RuneCountInString(prefix+basis) + 1
	}
	body := strings.Join(lines, "\n") + "\n" + systemtext.Literal("deal.verdict_undo")
	var metadata *systemtext.Component
	if len(components) > 0 {
		components = append(components, systemtext.Sentence("deal.verdict_undo"))
		metadata = systemtext.Sequence(components[0], components[1:]...)
		metadata.Layout = "lines"
	}
	note, _, err := p.notes.LogActivityTx(ctx, tx, activities.LogActivityInput{
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("deal.updated"), Body: metadata},
		Kind:       string(commonapi.ActivityKindNote), Subject: &subject, Body: &body, Origin: activities.OriginSystemRemediation,
		Links: []activities.ActivityLinkInput{{EntityType: entityTypeDeal, EntityID: c.deal}},
	})
	if err != nil {
		return ids.Nil, fmt.Errorf("compose: writing the verdict on the deal's timeline: %w", err)
	}
	return ids.UUID(note.Id), nil
}

// verdictChangeLine names one change in plain words.
func verdictChangeLine(change deals.VerdictChange, seen deals.VerdictValues) string {
	return systemtext.Canonical(verdictChangeComponent(change, seen), "")
}

func verdictChangeComponent(change deals.VerdictChange, seen deals.VerdictValues) *systemtext.Component {
	switch change.Correction {
	case deals.VerdictCloseDateCorrection:
		return systemtext.Sentence("deal.verdict_date", systemtext.Date(change.CloseDate.Format(time.DateOnly)))
	case deals.VerdictStageMoveCorrection:
		return systemtext.Sentence("deal.verdict_stage", systemtext.Text(fmt.Sprint(change.Evidence["to_stage"])))
	case deals.VerdictAmountCorrection:
		currency := change.Currency
		if seen.Currency != nil {
			currency = *seen.Currency
		}
		return systemtext.Sentence("deal.verdict_amount", systemtext.Text(values.MajorUnits(change.AmountMinor, currency)), systemtext.Text(currency))
	default:
		return systemtext.Sentence("deal.verdict_probability", systemtext.Count(int64(change.Probability)))
	}
}

// record stores the verdict on the deal's receipt, with the checksum apply
// counted as assessed. skipped says why no model was asked.
func (p dealVerdictPass) record(
	ctx context.Context, c verdictCandidate, read dealVerdictRead, decisions []dealverdict.Decision, assessed, skipped string,
) error {
	stored := verdictRecord{
		For: c.owner.String(), Skipped: skipped, Sources: read.sources,
		Actions: make([]recordedAction, 0, len(decisions)),
	}
	for _, d := range decisions {
		stored.Actions = append(stored.Actions, recordedAction{
			Kind: d.Action.Kind, Outcome: d.Outcome, Confidence: float64(d.Action.Confidence),
			Reason: d.Action.Reason, Cited: d.Action.Cited, Unplaced: d.Unplaced, BlockedStage: blockedStage(read.in, d),
		})
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("compose: encoding the verdict: %w", err)
	}
	return database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		verdict := assurance.DealVerdict{
			DealID: c.deal, BasisDigest: c.digest,
			AssessedAt: p.now(), Actions: encoded,
		}
		verdict.InputChecksum = assessed
		var closeDate *time.Time
		if err := tx.QueryRow(ctx, `SELECT `+viabilityFingerprintSQL("d")+
			`, d.expected_close_date FROM deal d WHERE d.id = $1`, c.deal).
			Scan(&verdict.Fingerprint, &closeDate); err != nil {
			return fmt.Errorf("compose: reading the deal's checksum: %w", err)
		}
		if closeDate != nil && !closeDate.Before(read.in.Today) {
			next := closeDate.AddDate(0, 0, 1)
			verdict.NextDueAt = &next
		}
		for _, d := range decisions {
			switch d.Outcome {
			case dealverdict.DroppedNoRate:
				// Include rates stored between the rate lookup and this receipt.
				verdict.AssessedAt = c.started
			case deals.VerdictDroppedPaused, droppedNoOwner:
				// Candidate selection excludes these deals until the block lifts.
				verdict.NextDueAt = &read.in.Today
			case deals.VerdictDroppedOwnerCannotEdit, deals.VerdictDroppedMoved:
				// What moved may be another deal, which this deal's checksum leaves out.
				next := read.in.Today.AddDate(0, 0, 1)
				verdict.NextDueAt = &next
			}
		}
		return p.assurance.RecordVerdict(ctx, tx, verdict)
	})
}
