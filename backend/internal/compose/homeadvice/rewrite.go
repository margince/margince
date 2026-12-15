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
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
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

// NewRewriter binds what a rewrite reads and writes. The seat is the reader's
// own: the model is shown only what the member it writes for may read.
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

// Rewrite brings the deal's sentence up to date for each member who has the
// deal on Home. It asks the model only when the deal's evidence, the prompt,
// the routing or a reader's language changed, and ModelCallFloor has passed.
// The key of the admitted input decides last: an input the model saw before, for
// this reader or another, is not asked again. Only the fingerprint moves.
func (r *Rewriter) Rewrite(ctx context.Context, deal ids.UUID) (Outcome, error) {
	// The sentence is written from the stored standing, so that has to be
	// current first. The consumer of the same event may not have run yet.
	if err := r.standings.RecomputeOne(ctx, deal); err != nil {
		return Outcome{}, err
	}
	targets, err := r.targets(ctx, deal)
	if err != nil || len(targets) == 0 {
		return Outcome{}, err
	}
	run := &pass{r: r, routingKey: standingline.RoutingKey(r.routing())}
	for _, target := range targets {
		if target.Shown != nil {
			run.written = append(run.written, *target.Shown)
		}
	}
	// One reader's failed call leaves the others their sentence.
	var failed []error
	for _, target := range targets {
		if err := run.write(ctx, target); err != nil {
			failed = append(failed, err)
		}
	}
	if err := run.successor(ctx, targets); err != nil {
		failed = append(failed, err)
	}
	return Outcome{RunAgainAt: run.runAgainAt}, errors.Join(failed...)
}

// successor asks for another run when somebody got the deal on Home while the
// model wrote. The event of that change queued nothing, because one job for the
// deal was running.
func (p *pass) successor(ctx context.Context, before []generatedsummary.DealAdviceTarget) error {
	if !p.asked || !p.runAgainAt.IsZero() {
		return nil
	}
	after, err := p.r.targets(ctx, before[0].DealID)
	if err != nil {
		return err
	}
	for _, now := range after {
		if !slices.ContainsFunc(before, func(t generatedsummary.DealAdviceTarget) bool { return t.ReaderID == now.ReaderID }) {
			p.runAgainAt = p.r.now()
		}
	}
	return nil
}

// pass is one rewrite of one deal, across its readers.
type pass struct {
	r          *Rewriter
	routingKey string
	// written are the rows the deal has, the stored ones and this pass's own.
	written []generatedsummary.DealAdvice
	// asked says this pass called the model, so the floor has been checked.
	asked      bool
	runAgainAt time.Time
}

// write brings one reader's sentence up to date.
func (p *pass) write(ctx context.Context, target generatedsummary.DealAdviceTarget) error {
	r := p.r
	lang := r.language(ctx, target)
	if r.upToDate(target, lang, p.routingKey) {
		return nil
	}
	input, readable, err := r.input(ctx, target)
	if err != nil || !readable {
		return err
	}
	if target.DealOwner && len(input.Recent) == 0 {
		// Nothing is stored, so the nightly pass looks again: the owner may be
		// given access without the standing changing.
		return nil
	}
	inputKey, err := standingline.Fingerprint(input, r.routing(), lang)
	if err != nil {
		return err
	}
	seen, err := parseIDs(input.Activities())
	if err != nil {
		return err
	}
	advice := generatedsummary.DealAdvice{
		DealID: target.DealID, ReaderID: target.ReaderID, Fingerprint: target.Fingerprint, Language: lang,
		Seen: seen, InputKey: inputKey, RoutingKey: p.routingKey,
	}
	if len(input.Recent) == 0 {
		// The nightly pass retries this account owner separately. An empty
		// row keeps the other readers’ sentences current without timing a call.
		advice.WrittenAt = time.Unix(0, 0).UTC()
		return r.save(ctx, advice)
	}
	if same := p.sameInput(target.ReaderID, inputKey); same != nil {
		kept := *same
		kept.ReaderID, kept.Fingerprint = target.ReaderID, target.Fingerprint
		return r.save(ctx, kept)
	}
	return p.ask(ctx, target, input, advice)
}

// sameInput is a sentence already written from this input, the reader's own
// before another's. The model would be shown what it was shown before, so that
// sentence stands. The time of its call is kept, so the floor counts from it.
func (p *pass) sameInput(reader ids.UUID, inputKey string) *generatedsummary.DealAdvice {
	var found *generatedsummary.DealAdvice
	for i, row := range p.written {
		if row.InputKey != inputKey || row.Fingerprint == "" {
			continue
		}
		if found == nil || row.ReaderID == reader {
			found = &p.written[i]
		}
	}
	return found
}

// ask calls the model for one reader and stores the answer. The floor is
// checked once a pass: the calls for a deal's readers count as one.
func (p *pass) ask(ctx context.Context, target generatedsummary.DealAdviceTarget, input standingline.Input, advice generatedsummary.DealAdvice) error {
	r := p.r
	if !p.asked {
		ready, wait, err := r.floorEnds(ctx, target.DealID)
		if err != nil || wait {
			p.runAgainAt = ready
			return err
		}
		p.asked = true
	}
	advice.WrittenAt = r.now().UTC()
	run, _ := principal.CorrelationID(ctx)
	advice.ModelRunID = &run
	answer, askErr := standingline.Write(
		ai.WithSubject(ctx, ids.From[ids.DealKind](target.DealID).Ref(), ""), r.lane, input, advice.Language)
	stored, err := r.record(ctx, advice, answer, askErr)
	if err != nil {
		return err
	}
	p.written = append(p.written, stored)
	again, err := r.afterCall(ctx, target, advice)
	if !again.IsZero() {
		p.runAgainAt = again
	}
	return err
}

// upToDate says the stored sentence was written from this evidence, under this
// prompt and routing, in this language. A row of a reader who could open nothing
// is never up to date: access given later moves no fingerprint.
func (r *Rewriter) upToDate(target generatedsummary.DealAdviceTarget, lang, routingKey string) bool {
	shown := target.Shown
	return shown != nil && shown.Fingerprint == target.Fingerprint && shown.RoutingKey == routingKey &&
		shown.Language == lang && len(shown.Seen) > 0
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

// record stores what the model answered and returns the row, or stamps a failed
// call.
func (r *Rewriter) record(ctx context.Context, advice generatedsummary.DealAdvice, answer standingline.Answer, askErr error) (generatedsummary.DealAdvice, error) {
	switch {
	case askErr != nil:
		// The call is stamped so the floor counts it, and marked out of date so
		// the nightly pass tries again.
		advice.Fingerprint, advice.InputKey, advice.RoutingKey = "", "", ""
		if err := r.stamp(ctx, advice); err != nil {
			return advice, err
		}
		return advice, fmt.Errorf("write the Home sentence of a deal: %w", askErr)
	case answer.Text == "" || len(answer.Cited) == 0:
		// Too little to say. The evidence is read, so it is not asked again.
		return advice, r.save(ctx, advice)
	}
	cited, err := parseIDs(answer.Cited)
	if err != nil {
		return advice, err
	}
	advice.Text, advice.Evidence = answer.Text, cited
	return advice, r.save(ctx, advice)
}

// afterCall checks whether the deal changed while the model wrote. The save
// stored nothing for a changed deal, so the call is stamped. The job runs again
// at the time answered, once the call floor has passed. Zero means done.
func (r *Rewriter) afterCall(ctx context.Context, before generatedsummary.DealAdviceTarget, advice generatedsummary.DealAdvice) (time.Time, error) {
	after, ok, err := r.target(ctx, before.DealID, before.ReaderID)
	if err != nil || !ok || after.Fingerprint == before.Fingerprint {
		return time.Time{}, err
	}
	if after.Shown == nil || after.Shown.WrittenAt.Before(advice.WrittenAt) {
		advice.Text, advice.Evidence, advice.Fingerprint = "", nil, ""
		if err := r.stamp(ctx, advice); err != nil {
			return time.Time{}, err
		}
	}
	return advice.WrittenAt.Add(ModelCallFloor), nil
}

func (r *Rewriter) targets(ctx context.Context, deal ids.UUID) ([]generatedsummary.DealAdviceTarget, error) {
	var out []generatedsummary.DealAdviceTarget
	err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) (err error) {
		out, err = generatedsummary.ReadDealAdviceTargetsTx(ctx, tx, deal)
		return err
	})
	return out, err
}

// target is the deal for one reader as of now, and false once the reader no
// longer has it on Home.
func (r *Rewriter) target(ctx context.Context, deal, reader ids.UUID) (generatedsummary.DealAdviceTarget, bool, error) {
	targets, err := r.targets(ctx, deal)
	if err != nil {
		return generatedsummary.DealAdviceTarget{}, false, err
	}
	i := slices.IndexFunc(targets, func(t generatedsummary.DealAdviceTarget) bool { return t.ReaderID == reader })
	if i < 0 {
		return generatedsummary.DealAdviceTarget{}, false, nil
	}
	return targets[i], true, nil
}

// language is the reader's chosen display language, else the installation's.
// Home reads it the same way.
func (r *Rewriter) language(ctx context.Context, target generatedsummary.DealAdviceTarget) string {
	if textlang.Known(target.Locale) {
		return target.Locale
	}
	return identity.BaseLanguageForPrompt(ctx, r.pool)
}

// input reads what the sentence is written from, on the reader's own seat. That
// is the activities the standing cites. A reader who may open none of those
// gets the deal's newest calls, mails and meetings they may open. One who may
// not read the deal gets an empty input. It answers false for no seat.
func (r *Rewriter) input(ctx context.Context, target generatedsummary.DealAdviceTarget) (standingline.Input, bool, error) {
	var (
		seat context.Context
		ok   bool
		deal map[ids.UUID]bool
	)
	if err := database.WithTx(ctx, r.pool, func(tx pgx.Tx) (err error) {
		if seat, ok, err = r.seat(ctx, tx, target.ReaderID); err != nil || !ok {
			return err
		}
		deal, err = auth.VisibleSubset(seat, tx, "deal", []ids.UUID{target.DealID})
		return err
	}); err != nil || !ok {
		return standingline.Input{}, false, err
	}
	if !deal[target.DealID] {
		return standingline.FromActivities(Kind, "", nil), true, nil
	}
	input, err := r.inputAs(seat, target) //nolint:contextcheck // the seat context is derived from ctx by SeatContext, and the analyzer loses it
	return input, err == nil, err
}

// inputAs reads the input on the reader's own seat.
func (r *Rewriter) inputAs(seat context.Context, target generatedsummary.DealAdviceTarget) (standingline.Input, error) {
	input, err := r.read(seat, target.Evidence)
	if err != nil || len(input.Recent) > 0 {
		return input, err
	}
	newest, err := r.newest(seat, target.DealID)
	if err != nil {
		return standingline.Input{}, err
	}
	return r.read(seat, newest)
}

// read folds the named activities the seat may open into the model's input.
func (r *Rewriter) read(seat context.Context, named []ids.UUID) (standingline.Input, error) {
	var rows []crmcontracts.Activity
	for _, id := range named {
		row, err := r.activities.GetActivity(seat, ids.From[ids.ActivityKind](id), storekit.LiveOnly)
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
			continue
		}
		if err != nil {
			return standingline.Input{}, err
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b crmcontracts.Activity) int { return b.OccurredAt.Compare(a.OccurredAt) })
	return standingline.FromActivities(Kind, "", rows), nil
}

// newest names the deal's newest calls, mails and meetings the seat may list.
func (r *Rewriter) newest(seat context.Context, deal ids.UUID) ([]ids.UUID, error) {
	now, limit := r.now(), standingline.RecentActivities
	var lists map[ids.UUID]activities.DealActivityList
	err := database.WithTx(seat, r.pool, func(tx pgx.Tx) (err error) {
		lists, err = activities.ListActivitiesByDealTx(seat, tx, []ids.UUID{deal}, activities.ListActivitiesInput{
			Kinds: []string{
				string(crmcontracts.ActivityKindCall), string(crmcontracts.ActivityKindEmail), string(crmcontracts.ActivityKindMeeting),
			},
			InteractionsAsOf: &now, Limit: &limit, FactsAndCreatorsOnly: true,
		})
		return err
	})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	}
	var out []ids.UUID
	for _, row := range lists[deal].Activities {
		out = append(out, ids.UUID(row.Id))
	}
	return out, err
}

// save stores the row only while the deal still gives its fingerprint. The
// reader it was written for must also still have the deal on Home. Any purge in
// flight goes first.
func (r *Rewriter) save(ctx context.Context, advice generatedsummary.DealAdvice) error {
	return generatedsummary.SaveDealAdvice(ctx, r.pool, advice, r.standingNow(advice, false))
}

// stamp records a call whose result cannot be shown. The fingerprint is empty,
// so no deal reads as current from it.
func (r *Rewriter) stamp(ctx context.Context, advice generatedsummary.DealAdvice) error {
	return generatedsummary.RecordDealAdviceAttempt(ctx, r.pool, advice, r.standingNow(advice, true))
}

// standingNow answers what the deal gives now: its fingerprint and the reader.
// A stamp has no fingerprint to compare, so it answers the reader alone.
func (r *Rewriter) standingNow(advice generatedsummary.DealAdvice, stamp bool) generatedsummary.Standing {
	return func(ctx context.Context) (string, error) {
		now, ok, err := r.target(ctx, advice.DealID, advice.ReaderID)
		if err != nil || !ok {
			return "", err
		}
		if stamp {
			return generatedsummary.DealAdviceStanding("", now.ReaderID), nil
		}
		return generatedsummary.DealAdviceStanding(now.Fingerprint, now.ReaderID), nil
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
