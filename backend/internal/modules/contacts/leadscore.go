// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	leadReply                 = "reply"
	leadScoreMax              = 100
	fitDecisionMakerPoints    = 15
	fitHighIntentSourcePoints = 20
	fitLowIntentSourcePenalty = -5
	inboundFloor              = 20
	exchangeFloor             = 40
	behavioralMeetingBooked   = 50
	heldFloor                 = 55
	buyerFactorPrefix         = "manual:" + buyerEvidence + ":"
	buyerEvidence             = "buyer_evidence"
	interestFloor             = 60
	needFloor                 = 80
	purchaseFloor             = 95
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

// BehavioralSignal carries the source activity for the score explanation.
type BehavioralSignal struct {
	Kind       string
	OccurredAt time.Time
	ActivityID ids.ActivityID
}

// ScoreFactor includes range adjustments so the explanation adds up to RawSum.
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

type LeadScoring struct {
	Score      int // RoundedSum bounded to 0..100 — what the record carries
	RoundedSum int // RawSum rounded half-up, before the clamp
	RawSum     float64
	Factors    []ScoreFactor
}

// Each milestone replaces the previous one. Repeated messages cannot
// establish a buying decision, and a booking never proves attendance.
func strongestActivity(signals []BehavioralSignal, now time.Time) ScoreFactor {
	var best ScoreFactor
	var incoming, sent *BehavioralSignal
	for i := range signals {
		signal := &signals[i]
		if signal.Kind != "meeting_booked" && signal.OccurredAt.After(now) {
			continue
		}
		switch signal.Kind {
		case leadReply:
			if incoming == nil {
				incoming = signal
			}
		case "outbound":
			if sent == nil {
				sent = signal
			}
		case "meeting_held", "meeting_booked":
			points := float64(behavioralMeetingBooked)
			if signal.Kind == "meeting_held" {
				points = heldFloor
			}
			if points > best.Points {
				best = ScoreFactor{Factor: signal.Kind, Points: points, SourceActivityIDs: []ids.ActivityID{signal.ActivityID}}
			}
		}
	}
	if best.Points > 0 || incoming == nil {
		return best
	}
	if sent == nil {
		return ScoreFactor{Factor: "inbound_message", Points: inboundFloor, SourceActivityIDs: []ids.ActivityID{incoming.ActivityID}}
	}
	return ScoreFactor{Factor: leadReply, Points: exchangeFloor, SourceActivityIDs: []ids.ActivityID{incoming.ActivityID, sent.ActivityID}}
}

// ScoreLeadDetail is the preview and automatic score. The live writer
// supplies the rep's evidence to the same calculation.
func ScoreLeadDetail(title string, intent SourceIntent, signals []BehavioralSignal, now time.Time) LeadScoring {
	return scoreReadiness(title, intent, signals, nil, now)
}

func scoreReadiness(title string, intent SourceIntent, signals []BehavioralSignal, manual []ScoreFactor, now time.Time) LeadScoring {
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
	stage := strongestActivity(signals, now)
	for _, f := range manual {
		if isBuyerFactor(f.Factor) {
			if f.SignalKind == "fact" {
				stage = f
			}
			continue
		}
		factors = append(factors, f)
	}
	var fit float64
	for _, f := range factors {
		fit += f.Points
	}
	if stage.Points > 0 {
		factors = append(factors, stage)
	}
	// Keep every input visible, including the amount excluded by the band.
	// Fit can refine a milestone but never supply the missing buyer evidence.
	low, high := readinessRange(stage.Points)
	raw := fit + stage.Points
	limited := min(max(raw, low), high)
	if limited != raw {
		factors = append(factors, ScoreFactor{Factor: "readiness_limit", Points: limited - raw})
	}
	rounded := int(math.Floor(limited + 0.5))
	return LeadScoring{Score: min(max(rounded, 0), leadScoreMax), RoundedSum: rounded, RawSum: limited, Factors: factors}
}

func readinessRange(floor float64) (float64, float64) {
	switch floor {
	case purchaseFloor:
		return floor, leadScoreMax
	case needFloor:
		return floor, purchaseFloor - 1
	case interestFloor:
		return floor, needFloor - 1
	case heldFloor:
		return floor, interestFloor - 1
	case behavioralMeetingBooked:
		return floor, heldFloor - 1
	case exchangeFloor:
		return floor, behavioralMeetingBooked - 1
	default:
		return floor, exchangeFloor - 1
	}
}

func isBuyerFactor(factor string) bool {
	return strings.HasPrefix(factor, buyerFactorPrefix)
}

// VerifiedBuyer excludes overrides because a chosen score cannot verify intent.
func (l HomeLead) VerifiedBuyer() bool {
	return l.ScoreReason != nil && isBuyerFactor(*l.ScoreReason) && l.ScoreOverrideReason == nil
}
