// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeadvice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/standingline"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Kind is the record kind the sentence is written for. The status line prompt
// takes it as a label of the record, so no prompt changes.
const Kind = "deal"

// ModelCallFloor is how long a deal waits between two model calls. It is the
// floor of the deal card, so one deal never costs more than one call in the
// window whichever of the two asks.
const ModelCallFloor = dealstatus.ModelCallFloor

// Outcome says what a rewrite left to do.
type Outcome struct {
	// RunAgainAt is set when the deal changed during the call, or the call
	// floor has not passed. The job runs again then. Zero means done.
	RunAgainAt time.Time
}

// Reader is the activities store's read of one activity, as the system.
type Reader interface {
	GetActivity(ctx context.Context, id ids.ActivityID, archived storekit.ArchivedFilter) (crmcontracts.Activity, error)
}

// Standings brings a deal's stored standing up to date.
type Standings interface {
	RecomputeOne(ctx context.Context, deal ids.UUID) error
}

var _ Standings = (*dealstanding.Passes)(nil)

// Rewriter writes one deal's sentence.
type Rewriter struct {
	pool       *pgxpool.Pool
	standings  Standings
	seat       dealstatus.SeatContext
	activities Reader
	lane       standingline.Completer
	routing    func() string
	now        func() time.Time
}

// NewRewriter binds what a rewrite reads and writes. The seat is the owner's
// own: the model is shown only what the owner may read.
func NewRewriter(
	pool *pgxpool.Pool, standings Standings, seat dealstatus.SeatContext, activities Reader,
	lane standingline.Completer, routing func() string, now func() time.Time,
) *Rewriter {
	if routing == nil {
		routing = func() string { return "" }
	}
	return &Rewriter{
		pool: pool, standings: standings, seat: seat, activities: activities, lane: lane, routing: routing, now: now,
	}
}

// Rewrite brings the deal's sentence up to date. It asks the model at most
// once. It asks only when the deal's evidence, the prompt, the routing or the
// owner's language changed. The last call for the deal, by either writer, must
// also be older than ModelCallFloor. The key of the admitted input decides
// last. When the model would see what it saw before, the row is kept and only
// its fingerprint moves.
func (r *Rewriter) Rewrite(ctx context.Context, deal ids.UUID) (Outcome, error) {
	// The sentence is written from the stored standing, so that has to be
	// current first. The consumer of the same event may not have run yet.
	if err := r.standings.RecomputeOne(ctx, deal); err != nil {
		return Outcome{}, err
	}
	target, ok, err := r.target(ctx, deal)
	if err != nil || !ok {
		return Outcome{}, err
	}
	lang := r.language(ctx, target)
	routingKey := standingline.RoutingKey(r.routing())
	if r.upToDate(target, lang, routingKey) {
		return Outcome{}, nil
	}
	if ready, wait, err := r.floorEnds(ctx, deal); err != nil || wait {
		return Outcome{RunAgainAt: ready}, err
	}
	input, ownerCtx, err := r.input(ctx, target)
	if err != nil || ownerCtx == nil {
		return Outcome{}, err
	}
	if len(input.Recent) == 0 {
		// Nothing is stored, so the nightly pass looks again: the owner may be
		// given access without the standing changing.
		return Outcome{}, nil
	}
	inputKey, err := standingline.Fingerprint(input, r.routing(), lang)
	if err != nil {
		return Outcome{}, err
	}
	seen, err := parseIDs(input.Activities())
	if err != nil {
		return Outcome{}, err
	}
	if shown := target.Shown; shown != nil && shown.InputKey == inputKey && shown.Fingerprint != "" {
		return Outcome{}, r.keep(ctx, target, *shown)
	}
	asked := r.now().UTC()
	run, _ := principal.CorrelationID(ctx)
	answer, askErr := standingline.Write(
		ai.WithSubject(ctx, ids.From[ids.DealKind](deal).Ref(), ""), r.lane, input, lang)
	advice := generatedsummary.DealAdvice{
		DealID: deal, OwnerID: target.OwnerID, Fingerprint: target.Fingerprint, Language: lang,
		Seen: seen, InputKey: inputKey, RoutingKey: routingKey, WrittenAt: asked, ModelRunID: &run,
	}
	if err := r.record(ctx, advice, answer, askErr); err != nil {
		return Outcome{}, err
	}
	return r.afterCall(ctx, target, advice)
}

// upToDate says the stored sentence was written from this evidence, under this
// prompt and routing, in this language.
func (r *Rewriter) upToDate(target generatedsummary.DealAdviceTarget, lang, routingKey string) bool {
	shown := target.Shown
	return shown != nil && shown.Fingerprint == target.Fingerprint && shown.RoutingKey == routingKey &&
		shown.Language == lang
}

// floorEnds says whether the call floor of the deal has not passed, and when
// it does. A call by the deal card counts as much as one of the Home sentence.
func (r *Rewriter) floorEnds(ctx context.Context, deal ids.UUID) (time.Time, bool, error) {
	var last time.Time
	var found bool
	if err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) (err error) {
		last, found, err = generatedsummary.LastModelCallTx(ctx, tx, deal)
		return err
	}); err != nil {
		return time.Time{}, false, err
	}
	ready := last.Add(ModelCallFloor)
	return ready, found && r.now().Before(ready), nil
}

// keep moves the fingerprint of a stored row to the deal's current one. The
// model would be shown what it was shown before, so its sentence stands. The
// time of the call is kept, so the floor still counts from it.
func (r *Rewriter) keep(ctx context.Context, target generatedsummary.DealAdviceTarget, shown generatedsummary.DealAdvice) error {
	shown.Fingerprint = target.Fingerprint
	return r.save(ctx, shown)
}

// record stores what the model answered, or stamps a failed call.
func (r *Rewriter) record(ctx context.Context, advice generatedsummary.DealAdvice, answer standingline.Answer, askErr error) error {
	switch {
	case askErr != nil:
		// The call is stamped so the floor counts it, and marked out of date so
		// the nightly pass tries again.
		advice.Fingerprint, advice.InputKey, advice.RoutingKey = "", "", ""
		if err := r.stamp(ctx, advice); err != nil {
			return err
		}
		return fmt.Errorf("write the Home sentence of a deal: %w", askErr)
	case answer.Text == "" || len(answer.Cited) == 0:
		// Too little to say. The evidence is read, so it is not asked again.
		return r.save(ctx, advice)
	}
	cited, err := parseIDs(answer.Cited)
	if err != nil {
		return err
	}
	advice.Text, advice.Evidence = answer.Text, cited
	return r.save(ctx, advice)
}

// afterCall checks whether the deal changed while the model wrote. The save
// stored nothing for a changed deal, so the call is stamped and the job runs
// again once the call floor has passed.
func (r *Rewriter) afterCall(ctx context.Context, before generatedsummary.DealAdviceTarget, advice generatedsummary.DealAdvice) (Outcome, error) {
	after, ok, err := r.target(ctx, before.DealID)
	if err != nil || !ok || after.Fingerprint == before.Fingerprint {
		return Outcome{}, err
	}
	if after.Shown == nil || after.Shown.WrittenAt.Before(advice.WrittenAt) {
		advice.Text, advice.Evidence, advice.Fingerprint = "", nil, ""
		if err := r.stamp(ctx, advice); err != nil {
			return Outcome{}, err
		}
	}
	return Outcome{RunAgainAt: advice.WrittenAt.Add(ModelCallFloor)}, nil
}

func (r *Rewriter) target(ctx context.Context, deal ids.UUID) (generatedsummary.DealAdviceTarget, bool, error) {
	var (
		target generatedsummary.DealAdviceTarget
		ok     bool
	)
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) (err error) {
		target, ok, err = generatedsummary.ReadDealAdviceTargetTx(ctx, tx, deal)
		return err
	})
	return target, ok, err
}

// language is the owner's chosen display language, else the installation's.
// Home reads it the same way for the owner as its reader.
func (r *Rewriter) language(ctx context.Context, target generatedsummary.DealAdviceTarget) string {
	if textlang.Known(target.OwnerLocale) {
		return target.OwnerLocale
	}
	return identity.BaseLanguageForPrompt(ctx, r.pool)
}

// input reads the activities the standing cites as the owner's seat, newest
// first. An activity the owner may not open, or whose content is withheld, is
// not shown to the model. The context it returns is nil when the owner has no
// seat to read as.
func (r *Rewriter) input(ctx context.Context, target generatedsummary.DealAdviceTarget) (standingline.Input, context.Context, error) {
	var ownerCtx context.Context
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		seat, ok, err := r.seat(ctx, tx, target.OwnerID)
		if ok {
			ownerCtx = seat
		}
		return err
	})
	if err != nil || ownerCtx == nil {
		return standingline.Input{}, nil, err
	}
	var rows []crmcontracts.Activity
	for _, id := range target.Evidence {
		row, err := r.activities.GetActivity(ownerCtx, ids.From[ids.ActivityKind](id), storekit.LiveOnly)
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
			continue
		}
		if err != nil {
			return standingline.Input{}, nil, err
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b crmcontracts.Activity) int { return b.OccurredAt.Compare(a.OccurredAt) })
	return standingline.FromActivities(Kind, "", rows), ownerCtx, nil
}

// save stores the row only while the deal still gives its fingerprint. The deal
// must also still belong to the owner the row was written for. Any purge in
// flight goes first.
func (r *Rewriter) save(ctx context.Context, advice generatedsummary.DealAdvice) error {
	return generatedsummary.SaveDealAdvice(ctx, r.pool, advice, r.standingNow(advice.DealID, false))
}

// stamp records a call whose result cannot be shown. The fingerprint is empty,
// so no deal reads as current from it.
func (r *Rewriter) stamp(ctx context.Context, advice generatedsummary.DealAdvice) error {
	return generatedsummary.RecordDealAdviceAttempt(ctx, r.pool, advice, r.standingNow(advice.DealID, true))
}

// standingNow answers what the deal gives now: its fingerprint and its owner.
// A stamp has no fingerprint to compare, so it answers the owner alone.
func (r *Rewriter) standingNow(deal ids.UUID, stamp bool) generatedsummary.Standing {
	return func(ctx context.Context) (string, error) {
		now, ok, err := r.target(ctx, deal)
		if err != nil || !ok {
			return "", err
		}
		if stamp {
			return generatedsummary.DealAdviceStanding("", now.OwnerID), nil
		}
		return generatedsummary.DealAdviceStanding(now.Fingerprint, now.OwnerID), nil
	}
}

func parseIDs(list []string) ([]ids.UUID, error) {
	out := make([]ids.UUID, len(list))
	for i, item := range list {
		parsed, err := ids.Parse(item)
		if err != nil {
			return nil, fmt.Errorf("cite an activity in a Home sentence: %w", err)
		}
		out[i] = parsed
	}
	return out, nil
}
