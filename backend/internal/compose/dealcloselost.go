// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Margince closing, as their owners' agent, the open deals the customer stopped
// answering. The evidence is the nightly input check's own (assuranceSubjects).
// After an Undo, a note, call or meeting a colleague logs restarts the silence
// count. Without one, the next check closes the deal again.

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// marginceActorID names Margince in the audit trail of a change it makes for
// a deal's owner. The row also carries on_behalf_of: the owner.
const marginceActorID = "agent:margince"

// silentDealCloser closes the deals whose customer stopped answering.
type silentDealCloser struct {
	pool       *pgxpool.Pool
	deals      *deals.Store
	users      *identity.Service
	activities *activities.Store
	now        func() time.Time
	log        *slog.Logger
}

func newSilentDealCloser(pool *pgxpool.Pool, log *slog.Logger) silentDealCloser {
	return silentDealCloser{
		pool:       pool,
		deals:      deals.NewStore(InstallationDB(pool), DealsInstallation()),
		users:      IdentityService(pool),
		activities: activities.NewStore(InstallationDB(pool)),
		now:        func() time.Time { return time.Now().UTC() },
		log:        log,
	}
}

// closeDecision is one deal the check would close, and why.
type closeDecision struct {
	reasonCode string
	reasonDays int
	// refusal is the message a refusal close was judged on.
	refusal ids.UUID
	deal    ids.DealID
	owner   ids.UUID
	code    string
	reason  string
}

// CloseWorkspace closes every due deal in the installation's workspace and
// reports how many it closed. One deal that cannot close does not stop the
// others; it is logged and tried again at the next check.
func (c silentDealCloser) CloseWorkspace(ctx context.Context) (int, error) {
	now := c.now()
	var due []closeDecision
	err := database.WithTx(ctx, c.pool, func(tx pgx.Tx) error {
		var err error
		due, err = closeCandidates(ctx, tx, now, nil)
		return err
	})
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, decision := range due {
		ok, err := c.closeOne(ctx, decision, now)
		if err != nil {
			c.log.WarnContext(ctx, "Margince could not close a silent deal",
				"deal_id", decision.deal, "error", err)
			continue
		}
		if ok {
			closed++
		}
	}
	return closed, nil
}

// closeOne closes one deal as its owner's agent. The close reads the owner's
// grants in its own transaction, before the deal row lock. Under that lock the
// rule judges the deal again. The re-check reads the deal's activities under
// their lock, so no verdict can change before commit.
func (c silentDealCloser) closeOne(ctx context.Context, decision closeDecision, now time.Time) (bool, error) {
	return c.deals.CloseAsLost(ctx, deals.CloseLostInput{
		DealID: decision.deal, Owner: decision.owner, ReasonCode: decision.code, Reason: decision.reason,
		SourceActivityID: decision.refusal,
		HoldEvidence: func(ctx context.Context, tx pgx.Tx) error {
			return activities.LockDealActivitiesTx(ctx, tx, decision.deal.UUID)
		},
		StillDue: func(ctx context.Context, tx pgx.Tx) (bool, error) {
			again, err := closeAssessments(ctx, tx, now, []ids.UUID{decision.deal.UUID})
			if err != nil || len(again) != 1 {
				return false, err
			}
			if reason := again[0].standing.reason; reason != closeDue {
				c.log.InfoContext(ctx, "a silent deal is no longer due to close", "deal_id", decision.deal, "reason", reason)
				return false, nil
			}
			return again[0].decision == decision, nil
		},
		Record: func(ctx context.Context, tx pgx.Tx) (ids.UUID, error) {
			return c.recordOnTimeline(ctx, tx, decision)
		},
		AsOwner: agentForTx(c.users, decision.owner, marginceActorID),
	})
}

// recordOnTimeline writes the close on the deal's timeline as a note. Its
// origin keeps it out of every recency clock, so it never reads as the
// deal being worked on.
func (c silentDealCloser) recordOnTimeline(ctx context.Context, tx pgx.Tx, decision closeDecision) (ids.UUID, error) {
	subject := systemtext.Literal("deal.lost")
	tail := []string{"deal.lost_undo"}
	if !decision.refusal.IsZero() {
		tail = append(tail, "deal.lost_refusal_linked")
	}
	sentences := []string{decision.reason + "."}
	for _, code := range tail {
		sentences = append(sentences, systemtext.Literal(code))
	}
	body := strings.Join(sentences, " ")
	var component *systemtext.Component
	if decision.reasonCode != "" {
		component = systemtext.Sentence(decision.reasonCode)
		if decision.reasonCode != "deal.customer_declined" {
			component.Args = []systemtext.Argument{systemtext.Count(int64(decision.reasonDays))}
		}
		following := make([]*systemtext.Component, 0, len(tail))
		for _, code := range tail {
			following = append(following, systemtext.Sentence(code))
		}
		component = systemtext.Sequence(component, following...)
		component.Layout = "sentences"
	}
	note, _, err := c.activities.LogActivityTx(ctx, tx, activities.LogActivityInput{
		SystemText: &systemtext.Message{Subject: systemtext.Sentence("deal.lost"), Body: component},
		Kind:       string(commonapi.ActivityKindNote), Subject: &subject, Body: &body, Origin: activities.OriginSystemRemediation,
		Links: []activities.ActivityLinkInput{{EntityType: entityTypeDeal, EntityID: decision.deal.UUID}},
	})
	if err != nil {
		return ids.Nil, fmt.Errorf("compose: writing the close on the deal's timeline: %w", err)
	}
	return ids.UUID(note.Id), nil
}

// closeAssessment is one open deal and what the close rule made of it.
type closeAssessment struct {
	decision closeDecision
	standing closeStanding
	facts    closeFacts
}

// closeCandidates reads the open deals the run tries to close, narrowed to only
// when it is not nil. It leaves each owner's switch to that deal's own close,
// so one failed read stops one deal.
func closeCandidates(ctx context.Context, tx pgx.Tx, now time.Time, only []ids.UUID) ([]closeDecision, error) {
	assumedOn := func(context.Context, pgx.Tx, ids.UUID, string) (approvals.AutonomyMode, error) {
		return approvals.ModeAuto, nil
	}
	assessed, err := assessCloses(ctx, tx, now, only, assumedOn)
	if err != nil {
		return nil, err
	}
	var out []closeDecision
	for _, a := range assessed {
		if a.standing.reason == closeDue {
			out = append(out, a.decision)
		}
	}
	return out, nil
}

// closeAssessments judges the deals in only by the whole close rule. The
// re-check under the row lock and the deal card both read it.
func closeAssessments(ctx context.Context, tx pgx.Tx, now time.Time, only []ids.UUID) ([]closeAssessment, error) {
	return assessCloses(ctx, tx, now, only, approvals.AutoApplyModeTx)
}

// assessCloses reads and judges each open deal, narrowed to only when it is not nil.
func assessCloses(
	ctx context.Context, tx pgx.Tx, now time.Time, only []ids.UUID, switchOf switchReader,
) ([]closeAssessment, error) {
	coverage := AssuranceCoverage(ctx, tx, now)
	subjects, err := assuranceSubjects(ctx, tx, now, coverage, only)
	if err != nil {
		return nil, err
	}
	rules, err := closeRulesAt(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	return judgeCloses(ctx, tx, rules, coverage, subjects, switchOf)
}

// switchReader reads one owner's close switch, holding it or not.
type switchReader func(ctx context.Context, tx pgx.Tx, rep ids.UUID, kind string) (approvals.AutonomyMode, error)

// judgeCloses applies the close rule to subjects already read, in their order.
func judgeCloses(
	ctx context.Context, tx pgx.Tx, rules closeRules, coverage []assurance.SourceCoverage,
	subjects []assurance.Subject, switchOf switchReader,
) ([]closeAssessment, error) {
	now := rules.now
	facts, err := closeFactsFor(ctx, tx, now, subjects)
	if err != nil {
		return nil, err
	}
	mailRead, err := closeMailRead(ctx, tx, now, coverage)
	if err != nil {
		return nil, err
	}
	switches := map[ids.UUID]bool{}
	out := make([]closeAssessment, 0, len(subjects))
	for _, subject := range subjects {
		dealFacts := facts[subject.DealID]
		if owner, err := ids.Parse(subject.Owner); err == nil {
			on, known := switches[owner]
			if !known {
				mode, err := switchOf(ctx, tx, owner, deals.DealCloseLostKind)
				if err != nil {
					return nil, fmt.Errorf("compose: reading the owner's close switch: %w", err)
				}
				on = mode == approvals.ModeAuto
				switches[owner] = on
			}
			dealFacts.switchedOn, dealFacts.mailRead = on, mailRead(&owner, dealFacts.mailboxes)
		}
		decision, standing := decideClose(subject, dealFacts, rules)
		out = append(out, closeAssessment{decision: decision, standing: standing, facts: dealFacts})
	}
	return out, nil
}

// closeRulesAt reads the installation's half of the close rule.
func closeRulesAt(ctx context.Context, tx pgx.Tx, now time.Time) (closeRules, error) {
	threshold, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), deals.SilentCloseDays)
	if err != nil {
		return closeRules{}, fmt.Errorf("compose: reading the silent close threshold: %w", err)
	}
	writes, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), deals.MaintenanceWritesEnabled)
	if err != nil {
		return closeRules{}, fmt.Errorf("compose: reading whether updates are paused: %w", err)
	}
	zone, err := installationZoneTx(ctx, tx)
	if err != nil {
		return closeRules{}, err
	}
	backfilled, err := capture.StakeholderBackfillDoneTx(ctx, tx)
	if err != nil {
		return closeRules{}, err
	}
	return closeRules{threshold: threshold, now: now, zone: zone, silenceHeld: !backfilled, paused: !writes}, nil
}

// closeMailRead answers whether every mailbox a deal's customer mail came
// through was read on time. The close counts mail of every audience, so a
// broken mailbox that carried a private thread blocks it too.
func closeMailRead(
	ctx context.Context, tx pgx.Tx, now time.Time, coverage []assurance.SourceCoverage,
) (func(owner *ids.UUID, mailboxes []string) bool, error) {
	byOwner, err := mailCoverageByOwner(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	byConnection, err := mailCoverageByConnection(ctx, tx, now)
	if err != nil {
		return nil, err
	}
	return dealMailCovered(sourceChecked(coverage, sourceMail), byOwner, byConnection), nil
}

// silenceReason names the silence the close was decided on. The reason reaches
// every reader of the deal. When mail not every member may read set the day
// (hidesDate), it names the threshold instead.
func silenceReason(silentDays int, hidesDate bool, threshold int) string {
	code, days := silenceReasonParts(silentDays, hidesDate, threshold)
	return fmt.Sprintf(systemtext.Copy(code, textlang.English), days)
}

func silenceReasonParts(silentDays int, hidesDate bool, threshold int) (string, int) {
	if hidesDate {
		return "deal.silent_threshold", threshold
	}
	return "deal.silent", silentDays
}
