// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	adviceReaderArg   = "reader"
	adviceRevisionKey = "revision"
)

const (
	adviceDepth = 10
	adviceLines = 256
	adviceBytes = 12 << 10
	// adviceSources is how many records one saved line may cite.
	adviceSources = 32
)

// AdviceLine uses a stable widget identity, independent of panel placement.
type AdviceLine struct {
	Widget      string
	SubjectType string
	Subject     ids.UUID
	Purpose     string
	Source      ids.UUID
}

// AdviceSource pins a claim to a particular record version.
type AdviceSource struct {
	Kind    string   `json:"kind"`
	ID      ids.UUID `json:"id"`
	Version int64    `json:"version"`
}

// AdviceSummary keeps each claim with the sources needed to check it.
type AdviceSummary struct {
	Action        string                  `json:"action"`
	Reason        string                  `json:"reason"`
	Owner         string                  `json:"owner,omitempty"`
	When          homereview.AdviceTiming `json:"when"`
	OwnerSources  []ids.UUID              `json:"owner_sources,omitempty"`
	WhenSources   []ids.UUID              `json:"when_sources,omitempty"`
	ActionSources []ids.UUID              `json:"action_sources"`
	ReasonSources []ids.UUID              `json:"reason_sources"`
}

// AdviceProposal tracks increasing generations across attempts on one line, including failed attempts.
// A pruned generation stays below the head even after its row is gone.
type AdviceProposal struct {
	Line       AdviceLine
	Access     AdviceAccess
	Expected   int64
	Generation int64
	Evidence   []AdviceSource
	Facts      string
	Rules      string
	Judged     time.Time
	GoodUntil  time.Time
	MaxAge     time.Duration
	ReaderZone string
	Summary    AdviceSummary
}

// AdviceVersion carries the timing and evidence behind a saved suggestion.
type AdviceVersion struct {
	ID        ids.UUID
	Revision  int64
	Published time.Time
	Validity  homereview.AdviceValidity
	AdviceProposal
}

var adviceToken = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$`)

func (l AdviceLine) valid() bool {
	return adviceToken.MatchString(l.Widget) && adviceToken.MatchString(l.Purpose) &&
		(l.SubjectType == dealKind || l.SubjectType == leadKind || l.SubjectType == activityKind) && !l.Subject.IsZero() && !l.Source.IsZero()
}

func (p AdviceProposal) valid(now time.Time) bool {
	if !p.Line.valid() || p.Expected < 0 || p.Generation < 1 || !adviceToken.MatchString(p.Facts) || !adviceToken.MatchString(p.Rules) ||
		len(p.Evidence) == 0 || len(p.Evidence) > adviceSources || p.MaxAge < time.Second || p.MaxAge > 30*24*time.Hour || p.MaxAge%time.Second != 0 ||
		strings.TrimSpace(p.Summary.Action) == "" || strings.TrimSpace(p.Summary.Reason) == "" {
		return false
	}
	if !p.check(now, p.ReaderZone).Evaluate().AllowAction {
		return false
	}
	return p.validEvidence()
}

func (p AdviceProposal) validEvidence() bool {
	subject, source := false, false
	seen := map[ids.UUID]bool{}
	for _, e := range p.Evidence {
		if seen[e.ID] || e.ID.IsZero() || e.Version < 1 {
			return false
		}
		seen[e.ID] = true
		subject = subject || e.Kind == p.Line.SubjectType && e.ID == p.Line.Subject
		source = source || e.ID == p.Line.Source
	}
	return subject && source && p.validClaims(seen)
}

func (p AdviceProposal) validClaims(seen map[ids.UUID]bool) bool {
	claims := [][]ids.UUID{p.Summary.ActionSources, p.Summary.ReasonSources}
	if p.Summary.Owner != "" {
		claims = append(claims, p.Summary.OwnerSources)
	} else if len(p.Summary.OwnerSources) > 0 {
		return false
	}
	if p.Summary.When != (homereview.AdviceTiming{}) {
		claims = append(claims, p.Summary.WhenSources)
	} else if len(p.Summary.WhenSources) > 0 {
		return false
	}
	for _, refs := range claims {
		if len(refs) == 0 || len(refs) > len(seen) {
			return false
		}
		unique := make(map[ids.UUID]bool, len(refs))
		for _, ref := range refs {
			if !seen[ref] || unique[ref] {
				return false
			}
			unique[ref] = true
		}
	}
	return true
}

const adviceKey = `reader_id=@reader AND widget=@widget AND subject_type=@kind AND subject_id=@subject AND purpose=@purpose AND source_id=@source`

func (l AdviceLine) args(reader ids.UUID) pgx.NamedArgs {
	return pgx.NamedArgs{adviceReaderArg: reader, "widget": l.Widget, "kind": l.SubjectType, "subject": l.Subject, "purpose": l.Purpose, "source": l.Source}
}

type adviceSeat struct{ reader, passport ids.UUID }

func currentAdviceSeat(ctx context.Context, tx pgx.Tx, write bool) (adviceSeat, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || !canUseAdvice(actor, write) {
		return adviceSeat{}, apperrors.ErrPermissionDenied
	}
	seat := adviceSeat{reader: actor.UserID}
	lock := ""
	if write {
		if err := lockReviewSeat(ctx, tx, actor.UserID); err != nil {
			return adviceSeat{}, err
		}
		lock = " FOR SHARE OF p,g NOWAIT"
	}
	err := tx.QueryRow(ctx, `SELECT p.id FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id AND p.on_behalf_of=g.user_id
 WHERE g.user_id=@reader AND g.agent_spec=@spec AND g.state='granted' AND p.revoked_at IS NULL
 AND p.expires_at>clock_timestamp() AND 'read'=ANY(p.scopes)`+lock, pgx.StrictNamedArgs{adviceReaderArg: actor.UserID, "spec": runner.HomeReviewSpec().Name}).Scan(&seat.passport)
	if storekit.IsLockTimeout(err) {
		return adviceSeat{}, apperrors.ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) || err == nil && actor.ActsAsItsUser() && actor.PassportID != seat.passport {
		return adviceSeat{}, apperrors.ErrPermissionDenied
	}
	return seat, err
}

// PublishAdvice checks the sources and the expected head in the caller's transaction.
func PublishAdvice(ctx context.Context, tx pgx.Tx, p AdviceProposal, now time.Time) (ids.UUID, error) {
	if !p.valid(now) {
		return ids.Nil, apperrors.ErrInvalidArgument
	}
	payload, err := json.Marshal(p.Summary)
	if err != nil {
		return ids.Nil, err
	}
	evidence, err := json.Marshal(p.Evidence)
	if err != nil {
		return ids.Nil, err
	}
	if len(payload)+len(evidence) > adviceBytes {
		return ids.Nil, apperrors.ErrInvalidArgument
	}
	seat, err := currentAdviceSeat(ctx, tx, true)
	if err != nil {
		return ids.Nil, err
	}
	if err := p.Line.requireRead(ctx); err != nil {
		return ids.Nil, err
	}
	if err := checkAdviceSources(ctx, tx, p.Line, p.Evidence); err != nil {
		return ids.Nil, err
	}
	if err := p.checkAccess(ctx, tx, now); err != nil {
		return ids.Nil, err
	}
	args := p.Line.args(seat.reader)
	args["generation"], args["facts"], args["rules"], args["payload"], args["evidence"] = p.Generation, homereview.AdviceFacts([]string{p.Facts}, p.Summary.When), p.Rules, payload, evidence
	args["judged"], args["now"], args["until"], args["age"], args["passport"] = p.Judged, now, p.GoodUntil, int64(p.MaxAge/time.Second), seat.passport
	args["access"] = p.Access[:]
	id, err := adviceHead(ctx, tx, args, p.Expected, p.Generation)
	if err != nil || !id.IsZero() {
		return id, err
	}
	id = ids.NewV7()
	args["id"], args[adviceRevisionKey] = id, p.Expected+1
	if _, err := tx.Exec(ctx, `INSERT INTO home_advice_revision
 (id,reader_id,passport_id,widget,subject_type,subject_id,purpose,source_id,revision,generation,
 schema_version,facts_key,ruleset,evidence,payload,judged_at,published_at,good_until,max_age_seconds,access_stamp)
 VALUES (@id,@reader,@passport,@widget,@kind,@subject,@purpose,@source,@revision,@generation,
 2,@facts,@rules,@evidence,@payload,@judged,@now,@until,@age,@access)`, args); err != nil {
		return ids.Nil, err
	}
	if p.Expected >= adviceDepth {
		args["floor"] = p.Expected + 1 - adviceDepth
		if _, err := tx.Exec(ctx, `DELETE FROM home_advice_revision WHERE `+adviceKey+` AND revision<=@floor`, args); err != nil {
			return ids.Nil, err
		}
	}
	return id, recordAdvice(ctx, tx, seat.reader, id, "published", p.Expected+1)
}

func adviceHead(ctx context.Context, tx pgx.Tx, args pgx.NamedArgs, expected, generation int64) (ids.UUID, error) {
	var id ids.UUID
	var rev, gen int64
	var replay, retired bool
	err := tx.QueryRow(ctx, `SELECT id,revision,generation,withdrawn_at IS NULL AND passport_id=@passport
 AND generation=@generation AND payload=@payload AND evidence=@evidence AND facts_key=@facts AND ruleset=@rules
 AND judged_at=@judged AND good_until=@until AND max_age_seconds=@age AND access_stamp=@access,withdrawn_at IS NOT NULL
 FROM home_advice_revision WHERE `+adviceKey+` ORDER BY revision DESC LIMIT 1`, args).Scan(&id, &rev, &gen, &replay, &retired)
	if errors.Is(err, pgx.ErrNoRows) && expected == 0 {
		return ids.Nil, checkLineBudget(ctx, tx, args, 1, 1)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.Nil, apperrors.ErrConflict
	}
	if err != nil {
		return ids.Nil, err
	}
	if replay && expected == rev-1 {
		return id, nil
	}
	if rev != expected || gen >= generation {
		return ids.Nil, apperrors.ErrConflict
	}
	if retired {
		return ids.Nil, checkLineBudget(ctx, tx, args, 1, 0)
	}
	return ids.Nil, nil
}

func recordAdvice(ctx context.Context, tx pgx.Tx, reader, id ids.UUID, action string, revision int64) error {
	const object = "user"
	change := "home_advice_" + action
	after := map[string]string{"action": change, adviceRevisionKey: fmt.Sprint(revision), "advice_id": id.String()}
	var audit ids.UUID
	var err error
	if action == "withdrawn" {
		before := map[string]string{"action": "home_advice_published", adviceRevisionKey: after[adviceRevisionKey], "advice_id": id.String()}
		audit, err = storekit.Audit(ctx, tx, "update", object, reader, before, after)
	} else {
		audit, err = storekit.AuditEvent(ctx, tx, "update", object, reader, after)
	}
	if err != nil {
		return err
	}
	return storekit.Emit(ctx, tx, audit, "reporting.changed", object, reader, eventsapi.InternalEventReportingChanged{Object: object, Action: change})
}

// AdviceAttempt identifies a generation even if it produced no advice.
type AdviceAttempt struct {
	Access               AdviceAccess
	Expected, Generation int64
	Retired              bool
}

// PrepareAdvice returns no prior text, even if the previous review expired.
// Reserve a generation and end this transaction before asking a model.
func PrepareAdvice(ctx context.Context, tx pgx.Tx, line AdviceLine, now time.Time) (AdviceAttempt, error) {
	if !line.valid() {
		return AdviceAttempt{}, apperrors.ErrInvalidArgument
	}
	seat, err := currentAdviceSeat(ctx, tx, true)
	if err != nil {
		return AdviceAttempt{}, err
	}
	if err := line.requireRead(ctx); err != nil {
		return AdviceAttempt{}, err
	}
	if err := line.ensureLive(ctx, tx); err != nil {
		return AdviceAttempt{}, err
	}
	args := line.args(seat.reader)
	var next AdviceAttempt
	next.Access, err = currentAdviceAccess(ctx, tx, now)
	if err != nil {
		return AdviceAttempt{}, err
	}
	err = tx.QueryRow(ctx, `SELECT revision,withdrawn_at IS NOT NULL FROM home_advice_revision WHERE `+adviceKey+` ORDER BY revision DESC LIMIT 1`, args).Scan(&next.Expected, &next.Retired)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AdviceAttempt{}, err
	}
	if live, heads := next.adds(); live > 0 {
		if err := checkLineBudget(ctx, tx, args, live, heads); err != nil {
			return AdviceAttempt{}, err
		}
	}
	err = tx.QueryRow(ctx, `SELECT greatest(nextval('home_advice_generation_seq'),coalesce((SELECT max(generation)+1 FROM home_advice_revision WHERE `+adviceKey+`),1))`, args).Scan(&next.Generation)
	return next, err
}

// adds counts what publishing will take. A retired line already has its head.
func (a AdviceAttempt) adds() (live, heads int) {
	switch {
	case a.Expected == 0:
		return 1, 1
	case a.Retired:
		return 1, 0
	}
	return 0, 0
}

// checkLineBudget asks whether more live lines and new heads still fit.
func checkLineBudget(ctx context.Context, tx pgx.Tx, args pgx.NamedArgs, live, heads int) error {
	args["live"], args["heads"] = live, heads
	var full bool
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE withdrawn_at IS NULL)+@live>@limit OR @heads>0 AND count(*)+@heads>@ceiling
 FROM (SELECT DISTINCT ON (widget,subject_type,subject_id,purpose,source_id)
 reader_id,widget,subject_type,subject_id,purpose,source_id,withdrawn_at FROM home_advice_revision WHERE reader_id=@reader
 ORDER BY widget,subject_type,subject_id,purpose,source_id,revision DESC) AS heads`, budgetArgs(args)).Scan(&full)
	if err != nil {
		return err
	}
	if full {
		return apperrors.ErrBudgetExceeded
	}
	return nil
}

func budgetArgs(args pgx.NamedArgs) pgx.NamedArgs {
	args["limit"], args["ceiling"] = adviceLines, adviceLines*adviceDepth
	return args
}

func (l AdviceLine) requireRead(ctx context.Context) error {
	switch l.SubjectType {
	case dealKind:
		return auth.Require(ctx, dealKind, principal.ActionRead)
	case leadKind:
		return auth.Require(ctx, leadKind, principal.ActionRead)
	case activityKind:
		return auth.Require(ctx, activityKind, principal.ActionRead)
	default:
		return apperrors.ErrInvalidArgument
	}
}

// An activity follows its audience and links instead of an owner column.
func (l AdviceLine) ensureLive(ctx context.Context, tx pgx.Tx) error {
	if l.SubjectType == activityKind {
		return auth.EnsureActivityContentVisibleLive(ctx, tx, l.Subject)
	}
	return auth.EnsureVisibleLive(ctx, tx, l.SubjectType, l.Subject)
}

func canUseAdvice(actor principal.Principal, write bool) bool {
	if !actor.HumanOrItsAgent() || actor.UserID.IsZero() || actor.Areas.Limited {
		return false
	}
	if actor.ActsAsItsUser() {
		return actor.Scopes.Has(principal.ScopeRead)
	}
	return !write
}
