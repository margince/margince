// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Lead scoring (formulas-and-rules §3): a transparent weighted-signal
// model — never trained ML (P6). The score decomposes to factors that
// sum exactly to it ("Explain This Score", AC-S1), decays behavioral
// signals on the one 2^(−t/halflife) primitive, and reads ONLY
// lead-local signals — the contact graph never leaks in.

import (
	"math"
	"regexp"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// §3 tunables (spec parameter registry names in comments).
const (
	leadScoreMax              = 100 // LEADSCORE_MAX
	behavioralHalflifeDays    = 14.0
	meetingHalflifeDays       = 60.0
	fitDecisionMakerPoints    = 15
	fitHighIntentSourcePoints = 20
	fitLowIntentSourcePenalty = -5
	behavioralReplyPoints     = 25
	behavioralMeetingHeld     = 30
	behavioralMeetingBooked   = 20
	behavioralLinkClickPoints = 4
	behavioralEmailOpenPoints = 2
)

// An assistant’s title may name the executive they support.
var (
	pastRole           = regexp.MustCompile(`(?i)\b(former|retired)\b[^,|;/]*`)
	functionalOwner    = regexp.MustCompile(`(?i)\b(product|process|service|data|system|platform|project|application|account|business process)[ -]+owner\b`)
	supportTitle       = regexp.MustCompile(`(?i)\b([ep]a to|assistant|assistent(in)?|assistenz|secretary|intern|trainee|office of|chief of staff)\b`)
	decisionMakerTitle = regexp.MustCompile(`(?i)\b(chief|[es]?vp|president|(?:co[- ]?)?founder|cco|managing director|general director|geschäftsführer(in)?|ceo|cfo|coo|cto|cio|cmo|cro|cpo|cso|cdo|cho|clo|chro|ciso|owner)\b`)
	departmentTitle    = regexp.MustCompile(`(?i)\b(head|director|general manager|department lead|team lead|(vertriebs|abteilungs|bereichs|team|geschäfts)?leiter(in)?)\b`)
	managerTitle       = regexp.MustCompile(`(?i)\b(manager|product[ -]owner|projektleiter(in)?)\b`)
)

func titleFactor(title string) ScoreFactor {
	title = pastRole.ReplaceAllString(title, "")
	switch {
	case title == "" || supportTitle.MatchString(title):
		return ScoreFactor{}
	case decisionMakerTitle.MatchString(functionalOwner.ReplaceAllString(title, "")):
		return ScoreFactor{Factor: "decision_maker_title", Points: fitDecisionMakerPoints}
	case departmentTitle.MatchString(title):
		return ScoreFactor{Factor: "department_lead_title", Points: 10}
	case managerTitle.MatchString(title):
		return ScoreFactor{Factor: "manager_title", Points: 5}
	default:
		return ScoreFactor{}
	}
}

// BehavioralSignal is one lead-linked engagement event; Kind names the
// §3.1 base-point row.
type BehavioralSignal struct {
	Kind       string // reply | meeting_held | meeting_booked | link_click | email_open
	OccurredAt time.Time
	ActivityID ids.ActivityID
}

// ScoreFactor is one Explain-This-Score row. Points is the contribution
// AFTER decay and BEFORE the rounding and clamping that produce the
// stored score, so factors sum to LeadScoring.RawSum — never, on their
// own, to the score itself.
type ScoreFactor struct {
	Factor            string           `json:"factor"`
	Points            float64          `json:"points"`
	BasePoints        float64          `json:"base_points,omitempty"`
	SourceActivityIDs []ids.ActivityID `json:"source_activity_ids,omitempty"`
	// WHO said it, and with what certainty — on a human-provided factor only.
	//
	// A score explanation that cannot say whose judgement it rests on is an
	// unattributed claim, and the `manual:` prefix only says that SOME human
	// supplied it. AC-S7a asks for the author and the kind as well, and the
	// three kinds are not interchangeable: a rep weighing whether to trust a
	// number reads a verified figure differently from a colleague's estimate.
	//
	// Retained WITH the entry rather than resolved at read time. The series is
	// a record of what the score was and why, and a later edit to the signal —
	// or its deletion — must not rewrite an explanation that was true when it
	// was computed.
	//
	// omitempty throughout: a machine factor OMITS these, which is a different
	// statement from carrying them empty.
	SetBy      *ids.UUID `json:"set_by,omitempty"`
	SignalKind string    `json:"signal_kind,omitempty"`
	Reason     *string   `json:"reason,omitempty"`
}

// LeadScoring is one run of §3.1 with its arithmetic left visible.
// Rounding and clamping are SEPARATE steps and a reader that cannot tell
// them apart misreports the second: raw 45.6 stores 46 with no clamp
// involved, and raw 100.6 rounds to 101 before the cap acts on it, so
// naming 100.6 as what was clamped states something that never happened
// (ADR-0105 §2).
type LeadScoring struct {
	Score      int // RoundedSum bounded to 0..100 — what the record carries
	RoundedSum int // RawSum rounded half-up, before the clamp
	RawSum     float64
	Factors    []ScoreFactor
}

// withManual folds a rep's own inputs into the run and re-derives the
// arithmetic, so the two intermediate values keep describing the total the
// score actually came from. Rounding and clamping run once, over the whole
// breakdown — applying them twice would round a rounded number.
func (s LeadScoring) withManual(manual []ScoreFactor) LeadScoring {
	if len(manual) == 0 {
		return s
	}
	factors := append(append([]ScoreFactor{}, s.Factors...), manual...)
	var sum float64
	for _, f := range factors {
		sum += f.Points
	}
	rounded := int(math.Floor(sum + 0.5))
	score := min(max(rounded, 0), leadScoreMax)
	return LeadScoring{Score: score, RoundedSum: rounded, RawSum: sum, Factors: factors}
}

var behavioralBasePoints = map[string]float64{
	"reply":          behavioralReplyPoints,
	"meeting_held":   behavioralMeetingHeld,
	"meeting_booked": behavioralMeetingBooked,
	"link_click":     behavioralLinkClickPoints,
	"email_open":     behavioralEmailOpenPoints,
}

// ScoreLeadDetail computes §3.1 at one instant and reports the score with
// its breakdown and the intermediate arithmetic, for the caller that has to
// persist an explanation rather than a number. An unknown signal kind
// contributes zero — column-readiness degradation, not an error. The
// origin's weight arrives resolved (OriginIntents.Of) because the weighting
// is the installation's lead_origin table, not a literal here.
func ScoreLeadDetail(title string, intent SourceIntent, signals []BehavioralSignal, now time.Time) LeadScoring {
	var factors []ScoreFactor

	if role := titleFactor(title); role.Points > 0 {
		factors = append(factors, role)
	}
	switch intent {
	case SourceIntentHigh:
		factors = append(factors, ScoreFactor{Factor: "high_intent_source", Points: fitHighIntentSourcePoints})
	case SourceIntentLow:
		factors = append(factors, ScoreFactor{Factor: "low_intent_source", Points: fitLowIntentSourcePenalty})
	case SourceIntentNeutral:
	}

	// One decayed factor per signal KIND, sources aggregated — the
	// breakdown stays readable when a lead has fifty opens. Order is
	// first-seen, so a fixed fixture yields a fixed breakdown.
	perKind := map[string]int{}
	for _, signal := range signals {
		base, known := behavioralBasePoints[signal.Kind]
		if !known {
			continue
		}
		// A booking dated ahead scores its base value: decay over a negative age would grow it.
		days := max(now.Sub(signal.OccurredAt).Hours()/24, 0)
		halfLife := behavioralHalflifeDays
		if signal.Kind == "meeting_booked" || signal.Kind == "meeting_held" {
			halfLife = meetingHalflifeDays
		}
		decayed := base * math.Exp2(-days/halfLife)
		ix, seen := perKind[signal.Kind]
		if !seen {
			ix = len(factors)
			perKind[signal.Kind] = ix
			factors = append(factors, ScoreFactor{Factor: signal.Kind, BasePoints: base})
		}
		factors[ix].Points += decayed
		factors[ix].SourceActivityIDs = append(factors[ix].SourceActivityIDs, signal.ActivityID)
	}

	var sum float64
	for _, f := range factors {
		sum += f.Points
	}
	rounded := int(math.Floor(sum + 0.5)) // round half-up per the worked example
	score := min(max(rounded, 0), leadScoreMax)
	return LeadScoring{Score: score, RoundedSum: rounded, RawSum: sum, Factors: factors}
}
