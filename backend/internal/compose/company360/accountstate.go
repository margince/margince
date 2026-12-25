// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The three readings the company page leads with: whose move it is, when each
// side last wrote, and how the relationship stands in parts.
//
// They sit together because they answer one question between them — is this
// account healthy, and whose turn is it — and because each replaced a piece of
// the old header: a 0-100 score nobody could scale, and a single "last touch"
// date that hid which side it belonged to.

import (
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/reporting"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// readLastTouch is LastTouchFor over a set of one, so the header and a queue
// row naming this account follow the same rule.
func (a *assembly) readLastTouch() error {
	touched, err := LastTouchFor(a.ctx, a.tx, []ids.CompanyID{a.companyID}, a.now, a.opts)
	if err != nil {
		return err
	}
	// An absent direction is how the null reaches the wire: nothing of that
	// direction was ever captured.
	touch := touched[a.companyID]
	a.out.LastInboundAt = touch.InboundAt
	a.out.LastOutboundAt = touch.OutboundAt
	a.out.LastInboundPrecision = activitywhen.Stated(touch.InboundPrecision)
	a.out.LastOutboundPrecision = activitywhen.Stated(touch.OutboundPrecision)
	direction := commonapi.RelationshipDirection(relstrength.Sides{TheyWrote: touch.InboundAt != nil, WeWrote: touch.OutboundAt != nil}.Direction())
	a.out.RelationshipDirection = &direction
	if c := touch.Contact; c != nil {
		a.out.LastContact = &companiesapi.Company360LastContact{
			ActivityId:        openapi_types.UUID(c.ActivityID.UUID),
			At:                c.At,
			OccurredPrecision: commonapi.OccurredPrecision(c.Precision),
			Kind:              companiesapi.Company360LastContactKind(c.Kind),
		}
	}
	return nil
}

// accountRelationshipTypes is the company's live types as the strip spells
// them. A company with none answers `[]`, never null: the contract declares an
// array, and a generated client reads null as a different shape.
func accountRelationshipTypes(types *[]companiesapi.CompanyRelationshipTypes) []companiesapi.Company360StateStripAccountRelationshipTypes {
	out := []companiesapi.Company360StateStripAccountRelationshipTypes{}
	if types == nil {
		return out
	}
	for _, relType := range *types {
		out = append(out, companiesapi.Company360StateStripAccountRelationshipTypes(relType))
	}
	return out
}

// readStateStrip is the three readings the overview leads with (AC-company-13).
//
// The account half needs no grant beyond the company the caller already
// read. The other two are gated independently and answer NULL rather than a
// zero when refused: "no open deals" and "you may not see the deals" are
// different facts, and only one of them is about the account.
func (a *assembly) readStateStrip() error {
	in, err := a.suggestionInputsOnce()
	if err != nil {
		return err
	}
	strip := companiesapi.Company360StateStrip{}
	if lc := a.out.Company.Status; lc != nil {
		strip.Account.Status = companiesapi.Company360StateStripAccountStatus(*lc)
	}
	strip.Account.RelationshipTypes = accountRelationshipTypes(a.out.Company.RelationshipTypes)
	strip.Dormancy = in.dormancy.wire()

	if in.timeline {
		strip.Engagement = new(struct {
			LastInboundAt         *time.Time                                       `json:"last_inbound_at,omitempty"`
			LastInboundPrecision  *commonapi.OccurredPrecision                     `json:"last_inbound_precision,omitempty"`
			LastOutboundAt        *time.Time                                       `json:"last_outbound_at,omitempty"`
			LastOutboundPrecision *commonapi.OccurredPrecision                     `json:"last_outbound_precision,omitempty"`
			State                 companiesapi.Company360StateStripEngagementState `json:"state"`
		})
		strip.Engagement.LastInboundAt = a.out.LastInboundAt
		strip.Engagement.LastOutboundAt = a.out.LastOutboundAt
		strip.Engagement.LastInboundPrecision = a.out.LastInboundPrecision
		strip.Engagement.LastOutboundPrecision = a.out.LastOutboundPrecision
		strip.Engagement.State = engagementState(in, a.now)
	}
	if in.pipeline {
		strip.Commercial = new(struct {
			BaseCurrency          *string             `json:"base_currency,omitempty"`
			ConvertedCount        int                 `json:"converted_count" minimum:"0"`
			FxAsOf                *openapi_types.Date `json:"fx_as_of,omitempty"`
			NextCloseOn           *openapi_types.Date `json:"next_close_on,omitempty"`
			OpenCount             int                 `json:"open_count" minimum:"0"`
			OpenPipelineMinorBase *int                `json:"open_pipeline_minor_base,omitempty"`
			PricedCount           int                 `json:"priced_count" minimum:"0"`
			StalledCount          int                 `json:"stalled_count" minimum:"0"`
		})
		fillCommercialStrip(strip.Commercial, in.open)
	}
	if in.contracts {
		strip.Contracts = new(struct {
			ActiveCount              int                 `json:"active_count" minimum:"0"`
			AnnualizedValueMinorBase *int                `json:"annualized_value_minor_base,omitempty"`
			BaseCurrency             *string             `json:"base_currency,omitempty"`
			CancellationEffectiveOn  *openapi_types.Date `json:"cancellation_effective_on,omitempty"`
			CancellationPending      bool                `json:"cancellation_pending"`
			NearestRenewalOn         *openapi_types.Date `json:"nearest_renewal_on,omitempty"`
			PricedCount              *int                `json:"priced_count,omitempty" minimum:"0"`
			TotalBasisValueMinorBase *int                `json:"total_basis_value_minor_base,omitempty"`
		})
		fillContractStrip(strip.Contracts, in.contractStrip)
	}
	// The worst thing standing open, or nothing. Null covers BOTH "no signal"
	// and "you may not read signals" on purpose: a strip that said "nothing is
	// wrong" to someone who cannot look would be answering a question it has
	// no standing to answer. The signals card is where the difference shows.
	facts, err := a.signalFactsOnce()
	if err != nil {
		return err
	}
	if facts.HasWorst {
		strip.Signal = new(struct {
			Kind     string                                          `json:"kind"`
			Severity companiesapi.Company360StateStripSignalSeverity `json:"severity"`
			Summary  string                                          `json:"summary"`
		})
		strip.Signal.Kind = facts.Worst.Kind
		strip.Signal.Severity = companiesapi.Company360StateStripSignalSeverity(facts.Worst.Severity)
		strip.Signal.Summary = a.svc.signalWords.ForReader(a.ctx, facts.Worst.Kind, facts.Worst.SummaryParams, facts.Worst.Summary)
	}
	a.out.StateStrip = &strip
	return nil
}

// fillCommercialStrip writes the open-pipeline reading. Null, not zero, when
// nothing could be priced: a zero would claim a pipeline that exists and is
// worth nothing, where the truth is that no open deal here carries a figure
// this page can convert (plan §4.2).
func fillCommercialStrip(out *struct {
	BaseCurrency          *string             `json:"base_currency,omitempty"`
	ConvertedCount        int                 `json:"converted_count" minimum:"0"`
	FxAsOf                *openapi_types.Date `json:"fx_as_of,omitempty"`
	NextCloseOn           *openapi_types.Date `json:"next_close_on,omitempty"`
	OpenCount             int                 `json:"open_count" minimum:"0"`
	OpenPipelineMinorBase *int                `json:"open_pipeline_minor_base,omitempty"`
	PricedCount           int                 `json:"priced_count" minimum:"0"`
	StalledCount          int                 `json:"stalled_count" minimum:"0"`
}, open pipeline,
) {
	out.OpenCount = open.OpenCount
	out.StalledCount = len(open.Stalled)
	out.PricedCount = open.Priced
	if open.Priced > 0 {
		value := int(open.ValueMinorBase)
		out.OpenPipelineMinorBase = &value
		out.BaseCurrency = &open.BaseCurrency
		out.ConvertedCount = open.Converted
		if open.FXAsOf != nil {
			out.FxAsOf = &openapi_types.Date{Time: *open.FXAsOf}
		}
	}
	if open.NextCloseOn != nil {
		out.NextCloseOn = &openapi_types.Date{Time: *open.NextCloseOn}
	}
}

// readHealth decomposes the relationship into the parts a reader can act on
// (AC-company-3), replacing the single 0-100 score the header used to lead
// with. That number was PO-F-3's MAX over the contacts, so one talkative
// contact spoke for the whole account; each part here names a fact instead.
//
// Every part is null when it cannot be computed rather than zero: zero is a
// claim about the ACCOUNT, and "nobody has written" and "you may not read the
// mail" are different answers.
func (a *assembly) readHealth() error {
	if err := auth.Require(a.ctx, "contact", principal.ActionRead); err != nil {
		return err
	}
	strengths, err := a.contactStrengths()
	if err != nil {
		return err
	}
	health := companiesapi.Company360Health{}

	var inbound *occurredday.Moment
	if at := a.out.LastInboundAt; at != nil {
		inbound = &occurredday.Moment{At: *at, DateOnly: occurredday.IsStatedDay(a.out.LastInboundPrecision)}
		loc, err := a.zone()
		if err != nil {
			return err
		}
		days := occurredday.DaysSince(*inbound, a.now, loc)
		health.DaysSinceLastInbound = &days
	}

	// The account's real surface: contacts who have actually interacted, not
	// contacts on file. A roster of ten who have never replied is not ten ways
	// in.
	active := 0
	var inbound90, outbound90 int
	for _, contact := range strengths {
		if contact.Strength.LastInteraction == nil {
			continue
		}
		active++
		inbound90 += contact.Strength.Inbound90d
		outbound90 += contact.Strength.Outbound90d
	}
	health.ActiveContacts = &active
	if total := inbound90 + outbound90; total > 0 {
		balance := float32(inbound90) / float32(total)
		health.ReplyBalance = &balance
	}
	// Too few contacts carrying the relationship is a shape a rep can fix, so it
	// is named rather than scored. It is the deal's rule over the account's
	// contacts, at the published threshold.
	if len(strengths) > 0 {
		thresholds, _, err := reporting.AccountCoverageThresholds(a.ctx, a.tx)
		if err != nil {
			return err
		}
		single := reporting.SingleThreaded(active > 0, active, *thresholds.MaxEngagedSeats)
		health.SingleThreaded = &single
	}

	// Commitments read out of conversations, either side's, that are still
	// owed and not yet a task. Null for a reader who may not see them.
	open, readable, err := a.svc.contacts.CountAccountCommitments(a.ctx, a.tx, a.companyID.UUID)
	if err != nil {
		return err
	}
	if readable {
		health.OpenCommitments = &open
	}

	lastMeeting, nextMeeting, err := a.readableMeetings()
	if err != nil {
		return err
	}
	if lastMeeting != nil {
		health.LastMeetingAt, health.LastMeetingPrecision = &lastMeeting.At, activitywhen.PrecisionOf(*lastMeeting)
	}

	loc, err := a.zone()
	if err != nil {
		return err
	}
	touch := relstrength.ReadInTouch(inbound, lastMeeting, nextMeeting, a.now, loc)
	rateHealthDimensions(&health, a.out.StateStrip, touch)

	a.out.Health = &health
	return nil
}
