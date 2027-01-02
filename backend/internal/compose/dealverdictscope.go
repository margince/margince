// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Which deal a quoted decision is for. One buyer may discuss several open
// deals. The capture deal topic check judges the quoted words against all of them.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dealverdict"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/dealseat"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// dealScopeCompetitors bounds the other open deals one passage is weighed
// against. A buyer with more leaves the passage unclear.
const dealScopeCompetitors = 20

// competingDeal is another open deal the same message could be about.
type competingDeal struct {
	ID      ids.UUID `json:"id"`
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Filed   bool     `json:"filed"`
}

// dealScopeFacts is what the record says about one activity's deal.
type dealScopeFacts struct {
	DealName  string          `json:"deal_name"`
	Project   string          `json:"project"`
	Relevance string          `json:"relevance"`
	Claimed   bool            `json:"claimed"`
	Others    []competingDeal `json:"others"`
}

// readDealScopeFacts reads the activity's link to the deal and the other open
// deals of its company, its participants or its own links. A link that is gone
// answers ErrNoRows.
func readDealScopeFacts(ctx context.Context, tx pgx.Tx, deal, activity ids.UUID) (dealScopeFacts, error) {
	var facts dealScopeFacts
	if err := tx.QueryRow(ctx, `
		SELECT d.name, coalesce(p.name, ''), coalesce(l.deal_relevance, ''),
		       coalesce(l.deal_relevance = $3 AND l.relevance_source = $4, false)
		  FROM deal d JOIN activity_link l ON l.deal_id = d.id LEFT JOIN project p ON p.id = d.project_id
		 WHERE d.id = $1 AND l.activity_id = $2`, deal, activity, relstrength.DealRelevant, relstrength.RelevanceByHuman).
		Scan(&facts.DealName, &facts.Project, &facts.Relevance, &facts.Claimed); err != nil {
		return facts, fmt.Errorf("compose: reading the deal link a change rests on: %w", err)
	}
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.name, coalesce((SELECT p.name FROM project p WHERE p.id = o.project_id), ''), filed.here
		  FROM deal o JOIN deal d ON d.id = $1
		 CROSS JOIN LATERAL (SELECT EXISTS (SELECT 1 FROM activity_link ol
		          WHERE ol.activity_id = $2 AND ol.deal_id = o.id AND `+relstrength.DealLinkStandsSQL("ol")+`) AS here) filed
		 WHERE o.id <> d.id AND o.status = 'open' AND o.archived_at IS NULL
		   AND (o.company_id = d.company_id OR filed.here
		        OR EXISTS (SELECT 1 FROM relationship seat JOIN activity_participant p ON p.contact_id = seat.contact_id
		                    WHERE seat.deal_id = o.id AND p.activity_id = $2 AND `+dealseat.CurrentSQL("seat")+`))
		 ORDER BY o.id LIMIT $3`, deal, activity, dealScopeCompetitors+1)
	if err != nil {
		return facts, fmt.Errorf("compose: reading the deals a passage may be about: %w", err)
	}
	facts.Others, err = pgx.CollectRows(rows, pgx.RowToStructByPos[competingDeal])
	if err != nil {
		return facts, fmt.Errorf("compose: reading the deals a passage may be about: %w", err)
	}
	return facts, nil
}

// digest names the facts, so the write can ask whether they still hold.
func (f dealScopeFacts) digest() (string, error) {
	encoded, err := json.Marshal(f)
	if err != nil {
		return "", fmt.Errorf("compose: digesting what a passage was weighed against: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:8]), nil
}

// unsureIsThisDeal reports whether words that name no work stand for this deal.
// They do when nothing competes. They also do when the message is marked as
// about it and is filed on no other open deal.
func (f dealScopeFacts) unsureIsThisDeal() bool {
	if len(f.Others) == 0 {
		return true
	}
	for _, other := range f.Others {
		if other.Filed {
			return false
		}
	}
	return f.Relevance == relstrength.DealRelevant
}

// colleagueSaidThisDeal reports a colleague's answer that the message is about
// this deal. A message also filed on another open deal is still weighed.
func (f dealScopeFacts) colleagueSaidThisDeal() bool {
	return f.Claimed && !slices.ContainsFunc(f.Others, func(o competingDeal) bool { return o.Filed })
}

// confirmScope drops each change whose words are not about this deal, and
// answers what each judged activity was weighed against.
func (p dealVerdictPass) confirmScope(
	ctx context.Context, deal ids.UUID, state dealverdict.State, decisions []dealverdict.Decision,
) ([]dealverdict.Decision, map[string]string, error) {
	scopes := map[dealverdict.Passage]dealverdict.Scope{}
	digests := map[string]string{}
	for _, passage := range dealverdict.Passages(decisions) {
		scope, digest, err := p.passageScope(ctx, deal, passage)
		if err != nil {
			return nil, nil, err
		}
		scopes[passage] = scope
		// The write compares with the first reading, so a deal opened between
		// two questions about one message stops it.
		if _, read := digests[passage.ActivityID]; !read {
			digests[passage.ActivityID] = digest
		}
	}
	return dealverdict.SettleScope(state, decisions, scopes), digests, nil
}

func (p dealVerdictPass) passageScope(
	ctx context.Context, deal ids.UUID, passage dealverdict.Passage,
) (dealverdict.Scope, string, error) {
	activity, err := ids.Parse(passage.ActivityID)
	if err != nil {
		return dealverdict.ScopeUnclear, "", fmt.Errorf("compose: a change cites %q, which is no activity id: %w", clampToken(passage.ActivityID), err)
	}
	var facts dealScopeFacts
	if err := database.WithTx(ctx, p.pool, func(tx pgx.Tx) error {
		var err error
		facts, err = readDealScopeFacts(ctx, tx, deal, activity)
		return err
	}); errors.Is(err, pgx.ErrNoRows) {
		// The link went away during the model call, and the write's own recheck says so.
		return dealverdict.ScopeThisDeal, "", nil
	} else if err != nil {
		return dealverdict.ScopeUnclear, "", err
	}
	digest, err := facts.digest()
	if err == nil && facts.colleagueSaidThisDeal() {
		return dealverdict.ScopeThisDeal, digest, nil
	}
	if err != nil || p.topics == nil || len(facts.Others) > dealScopeCompetitors {
		return dealverdict.ScopeUnclear, digest, err
	}
	checker := dealTopicChecker{db: InstallationDB(p.pool), brain: p.topics}
	scope, err := judgePassage(ctx, checker, deal, ids.From[ids.ActivityKind](activity), passage.Quote, facts)
	return scope, digest, err
}

// judgePassage asks about this deal beside every other one, as many per call
// as one check weighs. This deal must win each call.
func judgePassage(
	ctx context.Context, checker dealTopicChecker, deal ids.UUID, mail ids.ActivityID, quote string, facts dealScopeFacts,
) (dealverdict.Scope, error) {
	others := facts.Others
	for {
		n := min(len(others), capture.DealTopicCandidates-1)
		asked := []ids.UUID{deal}
		for _, other := range others[:n] {
			asked = append(asked, other.ID)
		}
		results, err := checker.judgeQuote(ctx, mail, asked, quote)
		if err != nil {
			return dealverdict.ScopeUnclear, err
		}
		if scope := scopeOf(results, deal, facts); scope != dealverdict.ScopeThisDeal {
			return scope, nil
		}
		if others = others[n:]; len(others) == 0 {
			return dealverdict.ScopeThisDeal, nil
		}
	}
}

// scopeOf reads one answer. Words confidently about this deal pass once every
// other deal is confidently ruled out, or the record leaves no doubt. Words confidently not about this deal belong
// elsewhere. Words that name no work pass where the record leaves no doubt.
func scopeOf(results []dealTopicResult, deal ids.UUID, facts dealScopeFacts) dealverdict.Scope {
	own, other, ruledOut := dealTopicResult{}, false, true
	for _, r := range results {
		if r.DealID == deal.String() {
			own = r
			continue
		}
		other = other || r.Verdict == dealTopicAbout
		ruledOut = ruledOut && r.Verdict == dealTopicNotAbout && r.Confidence >= dealTopicConfidenceFloor
	}
	confident := own.Confidence >= dealTopicConfidenceFloor
	switch {
	case own.Verdict == dealTopicAbout && confident && (ruledOut || !other && facts.unsureIsThisDeal()):
		return dealverdict.ScopeThisDeal
	case own.Verdict == dealTopicNotAbout && confident:
		return dealverdict.ScopeOtherDeal
	case own.Verdict == dealTopicUnsure && !other && facts.unsureIsThisDeal():
		return dealverdict.ScopeThisDeal
	}
	return dealverdict.ScopeUnclear
}

// scopeHolds asks, under the deal row lock, whether each judged activity is
// still weighed against the same deals.
func scopeHolds(ctx context.Context, tx pgx.Tx, deal ids.UUID, cited []string, judged map[string]string) (bool, error) {
	for _, raw := range cited {
		want, ok := judged[raw]
		if !ok {
			continue
		}
		activity, err := ids.Parse(raw)
		if err != nil {
			return false, fmt.Errorf("compose: rechecking a cited activity: %w", err)
		}
		facts, err := readDealScopeFacts(ctx, tx, deal, activity)
		if err != nil {
			return false, err
		}
		got, err := facts.digest()
		if err != nil || got != want {
			return false, err
		}
	}
	return true, nil
}
