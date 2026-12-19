// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"
)

// These weights reproduce the archived routing policy. They are ranking
// adjustments, not calibrated probabilities or permission thresholds.
const (
	reviewFloor           = .48
	relevanceDisagreement = .33
	actionDisagreement    = .36
	uncertainWork         = .27
	personalContext       = .12
	strongSkip            = .92
	maxIntentWords        = 92
)

// ScreenEvidence holds only derived signals and saved votes. History must be
// limited to earlier messages readable by the same person at this instant.
type ScreenEvidence struct {
	Features         Signals  `json:"Features"`
	Language         Signals  `json:"Language"`
	Style            Signals  `json:"Style"`
	Tags             Signals  `json:"Tags"`
	Hints            Signals  `json:"Hints"`
	Relations        Signals  `json:"Relations"`
	History          Signals  `json:"History"`
	Meta             Signals  `json:"Meta"`
	Subject          Signals  `json:"Subject"`
	Cues             Signals  `json:"Cues"`
	Intent           []string `json:"Intent"`
	Safe             bool     `json:"Safe"`
	WorkVote         string   `json:"WorkVote"`
	ActionVote       string   `json:"ActionVote"`
	Review           string   `json:"Review"`
	Actor            string   `json:"Actor"`
	Confidence       float64  `json:"Confidence"`
	ActionConfidence float64  `json:"ActionConfidence"`
}

type Signals map[string]bool

// ReplayScreens checks that every stored answer belongs to a selected route.
// Results follow input order. No identifiers or reference judgments are needed.
func ReplayScreens(rows []ScreenEvidence) ([]Screen, error) {
	if len(rows) == 0 {
		return nil, errors.New("provide at least one archived message")
	}
	results := make([]Screen, len(rows))
	ranked := make([]int, 0, len(rows))
	priority := make([]float64, len(rows))
	for i, e := range rows {
		if !e.validSignals() || !e.validVotes() {
			return nil, errors.New("supply complete message signals and only the selected decision votes")
		}
		local := e.local()
		priority[i] = e.priority(local)
		if e.eligible() && priority[i] >= reviewFloor {
			ranked = append(ranked, i)
		}
		results[i] = local
	}
	// Archive order breaks ties. Keep the same panel when testing a different policy.
	slices.SortStableFunc(ranked, func(i, j int) int { return cmp.Compare(priority[j], priority[i]) })
	selected := make([]bool, len(rows))
	for _, i := range ranked[:min(len(rows)/4, len(ranked))] {
		selected[i] = true
	}
	for i, e := range rows {
		if selected[i] != (e.Review != "") {
			return nil, errors.New("review votes do not match the uncertainty ranking")
		}
		direct := e.intent(e.voted(results[i]))
		original := e.replies(e.personal(e.explicit(direct)))
		thread := e.history(original, e.obligations(original))
		combined := e.reconcile(original, e.audience(thread))
		if e.needsActor(combined) != (e.Actor != "") {
			return nil, errors.New("attribution votes do not match the open obligations")
		}
		work := e.coordination(combined)
		screen := e.reactions(e.terms(e.paperwork(work)))
		if e.Features["cc"] && !e.Features["addressed"] {
			screen.Action = false
		}
		results[i] = screen
	}
	return results, nil
}

// Signals are sparse sets. An omitted set means the extractor did not run.
func (s Signals) valid(words string) bool {
	if s == nil {
		return false
	}
	vocabulary := " " + words + " "
	for key, on := range s {
		if !on || key == "" || strings.Contains(key, " ") || !strings.Contains(vocabulary, " "+key+" ") {
			return false
		}
	}
	return true
}

func (e ScreenEvidence) validSignals() bool {
	const topics = "ack ask bulk commerce commit finance greet legal meeting people personal pitch project secret travel wrapper"
	const features = topics + " addressed all_finance all_legal all_people all_personal all_secret all_travel auto cal cc credential direct empty file forward from in list long missing question quoted reply short substantial tiny truncated"
	f, m := e.Features, e.Meta
	if f["cal"] != m["calendar"] || f["auto"] != m["automated"] || f["reply"] != m["reply"] || f["list"] != m["bulk_header"] || f["file"] != m["attachment"] || f["in"] != m["inbound"] {
		return false
	}
	return e.Intent != nil && len(e.Intent) <= maxIntentWords && f.valid(features+" s_"+strings.ReplaceAll(topics, " ", " s_")) &&
		e.Subject.valid(topics) && e.Cues.valid(topics) &&
		e.Language.valid("applicant complete decision future present promise sales social") &&
		e.Style.valid("brief commitment conditional consumer explicit first forward_sensitive logistics offer personal pitch prior question thanks work") &&
		e.Tags.valid("bulk_pitch courtesy deadline delivered offer optional private_arrangement private_context promise question request requested_signature social solicitation") &&
		e.Hints.valid("ackonly agreement business calendar later list newsletter personal reply_needed task transaction unsubscribe") &&
		e.Relations.valid("auto_header consumer detail empty forwarding group minimal org_mention peer_cc peer_from peer_to people reference reschedule responded slot social transaction") &&
		e.History.valid("ask commerce commit finance legal meeting people personal project travel two_way") &&
		m.valid("attachment automated bcc bulk_header calendar cc forward from inbound long medium missing new outbound reply short simple_ack to uncertain social requested_signature private_arrangement bulk_pitch")
}

func (e ScreenEvidence) validVotes() bool {
	if !slices.Contains([]string{"", "WA", "WX", "NA", "NX", "UA", "UX", "invalid"}, e.Review) ||
		!slices.Contains([]string{"", "owner_request", "owner_promise", "other_actor", "already_done", "courtesy", "no_task", "uncertain", "invalid"}, e.Actor) {
		return false
	}
	if !e.eligible() {
		return e.WorkVote == "" && e.ActionVote == "" && e.Confidence == 0 && e.ActionConfidence == 0
	}
	return slices.Contains([]string{"work", "skip", "unknown"}, e.WorkVote) && (e.ActionVote == "yes" || e.ActionVote == "no") &&
		e.Confidence >= 0 && e.Confidence <= 1 && e.ActionConfidence >= 0 && e.ActionConfidence <= 1
}

func (e ScreenEvidence) priority(local Screen) float64 {
	score := 1 - math.Min(e.Confidence, e.ActionConfidence)
	if (e.WorkVote == "work") != local.Work {
		score += relevanceDisagreement
	}
	if (e.ActionVote == "yes") != local.Action {
		score += actionDisagreement
	}
	if e.WorkVote == "unknown" {
		score += uncertainWork
	}
	if e.Meta["private_arrangement"] {
		score += personalContext
	}
	return score
}
