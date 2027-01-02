// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What Margince's nightly verdict reads about one open deal. Activities are
// those every member may read, because the reason and its citations reach
// Home and the deal page.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealprivatemail"
	"github.com/margince/margince/backend/internal/compose/dealverdict"
	"github.com/margince/margince/backend/internal/compose/dealverdictsum"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// dealVerdictActivities bounds the activities one verdict reads, newest first.
const dealVerdictActivities = 30

// dealVerdictBodyChars bounds each activity's text in the prompt.
const dealVerdictBodyChars = 1500

// dealVerdictChecksumSQL is what a verdict read about one deal. It moves when
// the viability evidence, the deal's own fields, an offer or a stage move
// does. It also moves on what the stage move's row-lock rule reads: the
// criterion ledger and which participants stand on an own domain. It is
// stored after the verdict's own writes, so those never ask for a second
// reading. Every reader aliases the deal as d.
func dealVerdictChecksumSQL() string {
	return `md5(concat_ws('|', ` + viabilityFingerprintSQL("d") + `, d.amount_minor, d.currency,
		d.win_probability_override, d.win_probability_set_by, d.stage_id,
		(SELECT concat_ws('|', count(*), max(vo.updated_at)) FROM offer vo WHERE vo.deal_id = d.id),
		(SELECT concat_ws('|', count(*), max(vh.changed_at)) FROM deal_stage_history vh WHERE vh.deal_id = d.id),
		` + verdictCriteriaSQL + `,
		` + dealverdictsum.LedgerSQL + `, ` + dealverdictsum.OwnSideSQL() + `, ` + dealprivatemail.ChecksumSQL(dealVerdictActivities) + `))`
}

// verdictCriteriaSQL is what the deal's stage and the later ones ask for, so a
// change of criteria makes the deal due.
const verdictCriteriaSQL = `(SELECT string_agg(vc.id::text || ':' || vc.version, ',' ORDER BY vc.id)
		  FROM stage vcur JOIN stage vs ON vs.pipeline_id = vcur.pipeline_id AND vs.position >= vcur.position
		  JOIN stage_exit_criterion vc ON vc.stage_id = vs.id AND vc.archived_at IS NULL
		 WHERE vcur.id = d.stage_id)`

// dealVerdictRead is one deal's input and the state the rules check.
type dealVerdictRead struct {
	in dealverdict.Input
	// checksum is the deal's input checksum when it was read, before the
	// model call. The write compares it under the row lock.
	checksum string
	// acceptedOffers counts the offers accepted when the deal was read.
	acceptedOffers int
	state          dealverdict.State
	undone         map[string]time.Time
	// newestEvidenceAt is when the newest activity, offer or stage move
	// arrived. An Undo holds until something arrives after it.
	newestEvidenceAt time.Time
	sources          []verdictSource
	// scopes names, per judged activity, the deals its words were weighed against.
	scopes map[string]string
}

// readDealVerdict reads one deal's input in the caller's transaction.
func readDealVerdict(
	ctx context.Context, tx pgx.Tx, deal ids.UUID, prior json.RawMessage, today, now time.Time,
) (dealVerdictRead, error) {
	read := dealVerdictRead{in: dealverdict.Input{Today: today, ReadAt: now}}
	if err := readVerdictDeal(ctx, tx, deal, &read); err != nil {
		return read, err
	}
	steps := []func(context.Context, pgx.Tx, ids.UUID, *dealVerdictRead) error{
		readVerdictActivities, readVerdictPrivateMail, readVerdictOffers, readVerdictStageMoves, readVerdictEdits,
		readVerdictLaterStages, readVerdictExitCriteria,
	}
	for _, step := range steps {
		if err := step(ctx, tx, deal, &read); err != nil {
			return read, err
		}
	}
	earlier, err := decodeVerdictRecord(prior)
	if err != nil {
		return read, fmt.Errorf("compose: decoding the deal's earlier verdict: %w", err)
	}
	for _, action := range earlier.Actions {
		read.in.Prior = append(read.in.Prior, dealverdict.PriorAction{Kind: action.Kind, Outcome: action.Outcome})
	}
	read.state.Weighed = map[string]deals.WeighedEvidence{}
	for _, correction := range []string{deals.VerdictProbabilityCorrection, deals.VerdictAmountCorrection} {
		if read.state.Weighed[correction], err = deals.EvidenceWeighed(ctx, tx, ids.From[ids.DealKind](deal), correction); err != nil {
			return read, err
		}
	}
	read.state.Held = dealverdict.Holds(read.undone, read.newestEvidenceAt)
	return read, nil
}

func readVerdictDeal(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	seen := &read.state.Seen
	err := tx.QueryRow(ctx, `
		SELECT d.name, st.name, st.position, d.stage_id, d.amount_minor, d.currency::text, d.expected_close_date, d.close_date_provisional,
		       d.win_probability_override, d.win_probability_set_by,
		       `+deals.WinProbabilitySQL("d")+`, `+deals.WinProbabilitySourceSQL("d")+`,
		       `+deals.StageWinProbabilitySQL("d")+`, `+dealVerdictChecksumSQL()+`
		  FROM deal d JOIN stage st ON st.id = d.stage_id
		 WHERE d.id = $1`, deal).
		Scan(&read.in.DealName, &read.in.Stage, &read.in.StagePosition, &seen.StageID, &seen.AmountMinor, &seen.Currency, &seen.CloseDate,
			&seen.Provisional, &seen.Probability, &seen.ProbabilitySource,
			&read.in.Probability, &read.in.ProbabilitySource, &read.in.StageProbability, &read.checksum)
	if err != nil {
		return fmt.Errorf("compose: reading the deal a verdict judges: %w", err)
	}
	read.in.AmountMinor, read.in.Currency, read.in.CloseDate = seen.AmountMinor, seen.Currency, seen.CloseDate
	read.in.Provisional = seen.Provisional
	chances, err := chances.WinChances(ctx, tx, read.in.ReadAt, []ids.UUID{deal})
	if err != nil {
		return err
	}
	if chance, ok := chances[deal]; ok {
		read.in.WinChance, read.in.WinChanceLine = chance.Percent, chance.Line()
	}
	return nil
}

func readVerdictActivities(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	rows, err := tx.Query(ctx, `
		SELECT a.id::text, a.kind, coalesce(`+activities.WriterSideSQL("a", "true")+`, ''), a.occurred_at, coalesce(a.subject, ''),
		       left(coalesce((`+meetingoutcome.RecordBodySQL("a")+`), ''), $2), greatest(a.created_at, l.created_at), greatest(a.updated_at, l.created_at),
 coalesce(`+correspondence.AuthenticatedInboundSQL("a")+`,false),
 EXISTS (SELECT 1 FROM activity_participant p WHERE p.activity_id=a.id AND p.role='from' AND `+auth.ParticipantStandsSQL("p", "a")+`
 AND (p.user_id IS NOT NULL OR EXISTS (SELECT 1 FROM app_user u WHERE `+storekit.SeatLoginIsSQL("u", "p.address", "p.address_domain_folded")+` AND `+workforce.CaptureSeatSQL("u")+`))),
 `+relstrength.DealProgressSQL("a", "l.deal_id")+`
		  FROM activity_link l JOIN activity a ON a.id = l.activity_id
		 WHERE l.deal_id = $1 AND a.archived_at IS NULL AND a.kind IN ('email', 'meeting', 'call', 'note')
		   AND `+visibleToAllSQL("a")+` AND `+relstrength.OriginIsEngagementSQL("a")+` AND a.origin <> 'agent'
		   AND `+relstrength.DealEvidenceSQL("a", "l.deal_id")+`
		 ORDER BY a.occurred_at DESC, a.id DESC LIMIT $3`, deal, dealVerdictBodyChars+1, dealVerdictActivities)
	if err != nil {
		return fmt.Errorf("compose: reading the deal's activities: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var activity dealverdict.Activity
		var arrived time.Time
		if err := rows.Scan(&activity.ID, &activity.Kind, &activity.Direction, &activity.OccurredAt,
			&activity.Subject, &activity.Body, &activity.ArrivedAt, &arrived, &activity.AuthenticatedInbound, &activity.FromOurSide, &activity.ShowsProgress); err != nil {
			return err
		}
		// A cutoff after a date could hide a condition or a correction.
		if utf8.RuneCountInString(activity.Body) > dealVerdictBodyChars {
			_, size := utf8.DecodeLastRuneInString(activity.Body)
			activity.Body = activity.Body[:len(activity.Body)-size]
			activity.BodyTruncated = true
		}
		read.in.Activities = append(read.in.Activities, activity)
		read.newestEvidenceAt = laterOf(read.newestEvidenceAt, arrived)
	}
	slices.Reverse(read.in.Activities)
	return rows.Err()
}

func readVerdictPrivateMail(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	return dealprivatemail.Read(ctx, tx, deal, dealVerdictActivities, &read.in, &read.newestEvidenceAt)
}

func readVerdictOffers(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	rows, err := tx.Query(ctx, `
		SELECT net_minor, currency::text, status, accepted_at IS NOT NULL, updated_at
		  FROM offer WHERE deal_id = $1 AND archived_at IS NULL
		 ORDER BY accepted_at NULLS FIRST, id`, deal)
	if err != nil {
		return fmt.Errorf("compose: reading the deal's offers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var offer dealverdict.Offer
		var updated time.Time
		if err := rows.Scan(&offer.NetMinor, &offer.Currency, &offer.Status, &offer.Accepted, &updated); err != nil {
			return err
		}
		read.in.Offers = append(read.in.Offers, offer)
		read.newestEvidenceAt = laterOf(read.newestEvidenceAt, updated)
		if offer.Accepted {
			read.acceptedOffers++
			accepted := offer
			read.state.AcceptedOffer = &accepted
		}
	}
	return rows.Err()
}

func readVerdictStageMoves(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	rows, err := tx.Query(ctx, `
		SELECT coalesce(fs.name, ''), coalesce(ts.name, ''), h.changed_at, h.reversal_of IS NOT NULL
		  FROM deal_stage_history h
		  LEFT JOIN stage fs ON fs.id = h.from_stage_id
		  LEFT JOIN stage ts ON ts.id = h.to_stage_id
		 WHERE h.deal_id = $1 ORDER BY h.changed_at, h.id`, deal)
	if err != nil {
		return fmt.Errorf("compose: reading the deal's stage moves: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var move dealverdict.StageMove
		var undo bool
		if err := rows.Scan(&move.From, &move.To, &move.At, &undo); err != nil {
			return err
		}
		read.in.StageMoves = append(read.in.StageMoves, move)
		// An Undo's own move back is no news about the deal, so it does not
		// lift the hold the Undo set.
		if !undo {
			read.newestEvidenceAt = laterOf(read.newestEvidenceAt, move.At)
		}
	}
	return rows.Err()
}

// readVerdictEdits reads when a colleague last wrote each field a verdict may
// change, and when the owner last undid each verdict correction.
func readVerdictEdits(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	read.state.HumanEditedAt = map[string]time.Time{}
	read.undone = map[string]time.Time{}
	rows, err := tx.Query(ctx, `
		SELECT c.name, max(a.occurred_at)
		  FROM (VALUES ($2, ARRAY['expected_close_date']), ($3, ARRAY['amount_minor', 'currency']),
		               ($4, ARRAY['win_probability_override']), ($5, ARRAY['stage_id'])) c(name, cols)
		  JOIN audit_log a ON a.entity_type = 'deal' AND a.entity_id = $1 AND `+storekit.AuditForAUser("a")+`
		                  AND a.after ?| c.cols
		 GROUP BY c.name
		UNION ALL
		SELECT 'undone:' || correction, max(reversed_at) FROM deal_correction
		 WHERE deal_id = $1 AND reversed_at IS NOT NULL AND correction IN ($2, $3, $4, $5)
		 GROUP BY correction`, deal, deals.VerdictCloseDateCorrection, deals.VerdictAmountCorrection,
		deals.VerdictProbabilityCorrection, deals.VerdictStageMoveCorrection)
	if err != nil {
		return fmt.Errorf("compose: reading the deal's edits and undos: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var at time.Time
		if err := rows.Scan(&name, &at); err != nil {
			return err
		}
		if correction, ok := strings.CutPrefix(name, "undone:"); ok {
			read.undone[correction] = at
			continue
		}
		read.state.HumanEditedAt[name] = at
	}
	return rows.Err()
}

// readVerdictLaterStages reads the open stages after the deal's own in its
// pipeline: the only stages a move may go to.
func readVerdictLaterStages(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	rows, err := tx.Query(ctx, `
		SELECT st.id::text, st.name, st.position, st.win_probability
		  FROM deal d JOIN stage cur ON cur.id = d.stage_id
		  JOIN stage st ON st.pipeline_id = d.pipeline_id AND st.position > cur.position
		 WHERE d.id = $1 AND st.archived_at IS NULL AND st.semantic = $2
		 ORDER BY st.position`, deal, string(deals.SemanticOpen))
	if err != nil {
		return fmt.Errorf("compose: reading the stages a deal may move to: %w", err)
	}
	read.in.Later, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (dealverdict.StageOption, error) {
		var stage dealverdict.StageOption
		return stage, row.Scan(&stage.ID, &stage.Name, &stage.Position, &stage.Probability)
	})
	if err != nil {
		return fmt.Errorf("compose: reading the stages a deal may move to: %w", err)
	}
	return nil
}

// readVerdictExitCriteria reads the required exit criteria of the deal's
// stage and of every later stage, in pipeline order.
func readVerdictExitCriteria(ctx context.Context, tx pgx.Tx, deal ids.UUID, read *dealVerdictRead) error {
	rows, err := tx.Query(ctx, `
		SELECT c.id::text, st.position, st.name, c.label, c.kind, coalesce(c.hint, '')
		  FROM deal d JOIN stage cur ON cur.id = d.stage_id
		  JOIN stage st ON st.pipeline_id = d.pipeline_id AND st.position >= cur.position
		  JOIN stage_exit_criterion c ON c.stage_id = st.id
		 WHERE d.id = $1 AND st.archived_at IS NULL AND c.archived_at IS NULL AND c.required
		 ORDER BY st.position, c.position`, deal)
	if err != nil {
		return fmt.Errorf("compose: reading the deal's exit criteria: %w", err)
	}
	read.in.ExitCriteria, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (dealverdict.ExitCriterion, error) {
		var c dealverdict.ExitCriterion
		return c, row.Scan(&c.ID, &c.StagePosition, &c.Stage, &c.Label, &c.Kind, &c.Hint)
	})
	if err != nil {
		return fmt.Errorf("compose: reading the deal's exit criteria: %w", err)
	}
	return nil
}

// laterOf is the later of two instants.
func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
