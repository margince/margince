// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package forecasting

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReadingsToWire is exported so a share can render the same envelope a direct
// read renders. A second converter would be a second answer to what a reading
// looks like on the wire. The two would drift the first time a field was added.
func ReadingsToWire(
	period Period, scope Scope, in Readings, baseCurrency string, asOf time.Time,
) reportsapi.ForecastReadings {
	out := reportsapi.ForecastReadings{
		QualificationMode:  reportsapi.ForecastReadingsQualificationModeOff,
		PeriodStart:        openapi_types.Date{Time: period.StartDate},
		PeriodEnd:          openapi_types.Date{Time: period.EndDate},
		ScopeKind:          reportsapi.ForecastReadingsScopeKind(scope.Kind),
		WonMinor:           in.WonMinor,
		EvidenceMinor:      in.EvidenceMinor,
		LikelyThreshold:    in.LikelyThreshold,
		BySource:           bySourceToWire(in.BySource),
		OpenMinor:          in.OpenMinor,
		WeightedMinor:      in.WeightedMinor,
		EligibleCount:      in.EligibleCount,
		PricedCount:        in.PricedCount,
		ConfirmedDateCount: in.ConfirmedDateCount,
		FxMissingCount:     in.FxMissingCount,
		AsOf:               asOf,
		Timezone:           period.Zone.String(),
		BaseCurrency:       baseCurrency,
	}
	if scope.ID != nil {
		id := openapi_types.UUID(*scope.ID)
		out.ScopeId = &id
	}
	if in.Range != nil {
		out.RangeLowMinor, out.RangeHighMinor = &in.Range.LowMinor, &in.Range.HighMinor
	}
	return out
}

// bySourceToWire renders the per-source totals; a source with no deal reads 0.
func bySourceToWire(in map[ProbabilitySource]SourceTotal) reportsapi.ForecastBySource {
	total := func(source ProbabilitySource) reportsapi.ForecastSourceTotal {
		t := in[source]
		return reportsapi.ForecastSourceTotal{OpenMinor: t.OpenMinor, WeightedMinor: t.WeightedMinor}
	}
	return reportsapi.ForecastBySource{Stage: total(SourceStage), Human: total(SourceHuman), Margince: total(SourceMargince)}
}

func callToWire(in Call) reportsapi.ForecastCall {
	out := reportsapi.ForecastCall{
		Id:          openapi_types.UUID(in.ID),
		PeriodStart: openapi_types.Date{Time: in.PeriodStart},
		PeriodEnd:   openapi_types.Date{Time: in.PeriodEnd},
		ScopeKind:   reportsapi.ForecastCallScopeKind(in.Scope.Kind),
		AmountMinor: in.AmountMinor,
		Currency:    in.Currency,
		AuthorId:    openapi_types.UUID(in.AuthorID),
		CreatedAt:   in.CreatedAt,
	}
	if in.Scope.ID != nil {
		id := openapi_types.UUID(*in.Scope.ID)
		out.ScopeId = &id
	}
	if in.Note != "" {
		out.Note = &in.Note
	}
	if in.SupersedesID != nil {
		id := openapi_types.UUID(*in.SupersedesID)
		out.SupersedesId = &id
	}
	baseline := reportsapi.ForecastCallBaselineUnavailable
	if in.HasBaseline {
		baseline = reportsapi.ForecastCallBaselineCaptured
	}
	out.Baseline = &baseline
	return out
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// GetForecastMovement answers what moved between two snapshots.
func (h Handlers) GetForecastMovement(
	w http.ResponseWriter, r *http.Request, params reportsapi.GetForecastMovementParams,
) {
	reading := movementReading(params.Reading)
	out, err := h.store.Movement(r.Context(), reading,
		ids.UUID(params.From), ids.UUID(params.To))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, movementToWire(reading, out))
}

// movementReading is the reading a request asks for. Each deprecated qualified
// reading answers as the reading it was built on, and any other value goes to
// the store as sent.
func movementReading(sent *reportsapi.GetForecastMovementParamsReading) Reading {
	if sent == nil {
		return ReadingOpen
	}
	switch *sent {
	case reportsapi.GetForecastMovementParamsReadingQualifiedEvidence:
		return ReadingEvidence
	case reportsapi.GetForecastMovementParamsReadingQualifiedWeighted:
		return ReadingWeighted
	default:
		return Reading(*sent)
	}
}

func movementToWire(reading Reading, in Movement) reportsapi.ForecastMovement {
	out := reportsapi.ForecastMovement{
		Reading:      reportsapi.ForecastMovementReading(reading),
		BaseCurrency: in.BaseCurrency,
		OpeningMinor: in.OpeningMinor,
		ClosingMinor: in.ClosingMinor,
		// Empty, never nil. "Nothing moved" is a real answer and arrives shaped
		// like the array it is; nil marshals to null, which a reader takes for
		// "unknown".
		Buckets: []reportsapi.ForecastMovementBucket{},
		Deals:   []reportsapi.ForecastMovementDeal{},
	}
	for _, b := range in.Buckets {
		out.Buckets = append(out.Buckets, reportsapi.ForecastMovementBucket{
			Name:        reportsapi.ForecastMovementBucketName(b.Name),
			AmountMinor: b.AmountMinor,
			DealCount:   b.DealCount,
		})
	}
	for _, d := range in.Deals {
		wire := reportsapi.ForecastMovementDeal{
			Bucket:      d.Bucket,
			AmountMinor: d.AmountMinor,
			FromMinor:   d.FromMinor,
			ToMinor:     d.ToMinor,
		}
		if parsed, err := ids.Parse(d.DealID); err == nil {
			wire.DealId = openapi_types.UUID(parsed)
		}
		if d.AuditID != nil {
			id := openapi_types.UUID(*d.AuditID)
			wire.AuditId = &id
		}
		if d.ApprovalID != nil {
			id := openapi_types.UUID(*d.ApprovalID)
			wire.ApprovalId = &id
		}
		causes := make([]reportsapi.ForecastMovementDealCauses, 0, len(d.Causes))
		for _, cause := range d.Causes {
			causes = append(causes, reportsapi.ForecastMovementDealCauses(cause))
		}
		wire.Causes = &causes
		out.Deals = append(out.Deals, wire)
	}
	out.FocusActions = focusActionsToWire(in.FocusActions)
	return out
}

// focusActionsToWire renders the attribution; nil stays absent.
func focusActionsToWire(in *FocusAttribution) *reportsapi.ForecastMovementFocusActions {
	if in == nil {
		return nil
	}
	out := &reportsapi.ForecastMovementFocusActions{
		AmountMinor: in.AmountMinor, ShareBps: in.ShareBps,
		Deals: make([]reportsapi.ForecastMovementFocusDeal, 0, len(in.Deals)),
	}
	for _, deal := range in.Deals {
		wire := reportsapi.ForecastMovementFocusDeal{
			AmountMinor: deal.AmountMinor,
			Actions:     make([]reportsapi.ForecastMovementFocusAction, 0, len(deal.Actions)),
		}
		if parsed, err := ids.Parse(deal.DealID); err == nil {
			wire.DealId = openapi_types.UUID(parsed)
		}
		for _, action := range deal.Actions {
			row := reportsapi.ForecastMovementFocusAction{
				ActivityId: openapi_types.UUID(action.ActivityID),
				Kind:       reportsapi.ForecastMovementFocusActionKind(action.Kind), At: action.At,
			}
			if action.Subject != "" {
				row.Subject = &action.Subject
			}
			wire.Actions = append(wire.Actions, row)
		}
		out.Deals = append(out.Deals, wire)
	}
	return out
}

// ContributionsToWire renders the deals behind the won and open readings, in
// the order the readings hold them. The HTTP door and the forecast tool both
// render through it.
func ContributionsToWire(in []Contribution) []reportsapi.ForecastContribution {
	out := make([]reportsapi.ForecastContribution, 0, len(in))
	for _, c := range in {
		if !c.InOpen && !c.InWon {
			continue
		}
		dealID, err := ids.Parse(c.DealID)
		if err != nil {
			continue
		}
		row := reportsapi.ForecastContribution{
			DealId: openapi_types.UUID(dealID), DealName: c.Name, BaseMinor: c.BaseMinor,
			WeightedMinor: c.WeightedMinor, InWon: c.InWon, InOpen: c.InOpen,
			InEvidence:       c.InEvidence,
			TypedProbability: c.TypedProbability, ChanceInUse: c.StageProbability, EvidenceN: c.EvidenceN,
			Signals: wireSignals(c.Signals), Effect: c.Effect,
			AppliedProbability: AppliedProbability(c.StageProbability, c.Effect),
		}
		row.OwnerId = optionalWireID(c.Owner)
		row.StageId = optionalWireID(c.StageID)
		if c.Source != "" {
			source := reportsapi.ForecastContributionProbabilitySource(c.Source)
			row.ProbabilitySource = &source
		}
		if c.ExclusionReason != "" {
			reason := reportsapi.ForecastContributionExclusionReason(c.ExclusionReason)
			row.ExclusionReason = &reason
		}
		out = append(out, row)
	}
	return out
}

func wireSignals(in []Signal) []reportsapi.ForecastRiskSignal {
	out := make([]reportsapi.ForecastRiskSignal, len(in))
	for i, signal := range in {
		out[i] = reportsapi.ForecastRiskSignal{
			Code: reportsapi.ForecastRiskSignalCode(signal.Code), Days: signal.Days, Count: signal.Count,
			StageId: optionalWireID(signal.StageID), ClosesInDays: signal.ClosesInDays,
		}
		if signal.ClosePassed {
			out[i].ClosePassed = new(true)
		}
	}
	return out
}

func optionalWireID(raw string) *openapi_types.UUID {
	parsed := nullableID(raw)
	if parsed == nil {
		return nil
	}
	return new(openapi_types.UUID(*parsed))
}
