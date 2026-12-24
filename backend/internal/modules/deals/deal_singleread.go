// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// Reading ONE deal: the column list, the row read and the scan.
//
// Split from deal_read.go, which is the LIST path — its input, its filters, its
// sort fields and its page scan. The two were one file until the author columns
// pushed it past the 500-line cap, and they are two concepts: what a list of
// deals is, and what one deal is.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// A var rather than a const: the seat-name and meeting-ahead subselects are
// built by functions. The meeting-ahead one sits beside last_activity_at so the
// stalled flag reads both from one snapshot.
var dealColumns = `id, name, amount_minor, expected_arr_minor, arr_source_offer_id, currency,
	fx_rate_to_base::text, fx_rate_date, pipeline_id, stage_id,
	company_id, project_id, owner_id, partner_company_id, partner_attribution, status, lost_reason,
	lost_reason_code, lost_reason_basis, won_without_contract_reason, won_without_contract_detail,
	description, commercial_motion, priority, acquisition_source,
	expected_close_date, work_starts_on, close_date_provisional, closed_at, win_probability_override, win_probability_set_by,
	` + StageWinProbabilitySQL("") + `, wait_until, ` + PauseEndsSQL("") + `, last_activity_at,
	` + MeetingAheadSQL("") + `, ` + LastActivityDaySQL(dealTable) + `, ` + SeatTouchSQL("", "now()") + `,
	source, captured_by,
	source_system, source_author_id, source_author_name,
	` + sourceAuthorSeatNameSQL("deal") + `,
	version, created_at, updated_at, archived_at, legal_hold, merged_into_id`

// readDeal resolves one deal row; active names the custom-field columns
// to carry alongside the core ones — nil for internal decision reads
// whose result never reaches the wire.
func readDeal(ctx context.Context, tx pgx.Tx, id ids.DealID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (crmcontracts.Deal, error) {
	q := `SELECT ` + dealColumns + storekit.SelectSuffix(active) + ` FROM deal WHERE id = $1`
	if archived == storekit.LiveOnly {
		q += liveRowsClause
	}
	d, err := scanDeal(tx.QueryRow(ctx, q, id), active)
	if errors.Is(err, pgx.ErrNoRows) {
		return crmcontracts.Deal{}, apperrors.ErrNotFound
	}
	return d, err
}

// scanDeal scans core + active custom columns; extra receives any
// trailing expressions the caller's SELECT appended (the sorted list's
// cursor key).
func scanDeal(row pgx.Row, active []fieldcatalog.Column, extra ...any) (crmcontracts.Deal, error) {
	return scanDealColumns(row, active, nil, extra...)
}

// scanDealColumns is scanDeal for a SELECT that put more columns right after
// dealColumns, ahead of the custom-field ones. lead receives them.
func scanDealColumns(row pgx.Row, active []fieldcatalog.Column, lead []any, extra ...any) (crmcontracts.Deal, error) {
	var d crmcontracts.Deal
	var id, pipelineID, stageID ids.UUID
	var companyID, projectID, ownerID, partnerID, arrSource, mergedInto *ids.UUID
	var status string
	var override *int
	var overrideBy *string
	var stageProbability int
	var workStarts, expectedClose, waitUntil, fxRateDate, pauseEnds, seatTouch *time.Time
	var closeDateProvisional, meetingAhead, lastActivityDay bool
	var version int64

	var wonReason, motion, priority, lossBasis *string
	var sourceSystem, authorName, authorSeatName *string
	var authorID *ids.UUID
	dests := []any{
		&id, &d.Name, &d.AmountMinor, &d.ExpectedArrMinor, &arrSource, &d.Currency,
		&d.FxRateToBase, &fxRateDate, &pipelineID, &stageID,
		&companyID, &projectID, &ownerID, &partnerID, &d.PartnerAttribution, &status, &d.LostReason,
		&d.LostReasonCode, &lossBasis, &wonReason, &d.WonWithoutContractDetail,
		&d.Description, &motion, &priority, &d.AcquisitionSource,
		&expectedClose, &workStarts, &closeDateProvisional, &d.ClosedAt, &override, &overrideBy, &stageProbability, &waitUntil, &pauseEnds, &d.LastActivityAt,
		&meetingAhead, &lastActivityDay, &seatTouch,
		&d.Source, &d.CapturedBy,
		&sourceSystem, &authorID, &authorName, &authorSeatName,
		&version, &d.CreatedAt, &d.UpdatedAt, &d.ArchivedAt, &d.LegalHold, &mergedInto,
	}
	cf := storekit.ScanDests(active)
	if err := row.Scan(append(append(append(dests, lead...), cf...), extra...)...); err != nil {
		return d, err
	}
	if values := storekit.ExtractValues(active, cf); len(values) > 0 {
		d.AdditionalProperties = values
	}
	probability, source := EffectiveWinProbability(override, overrideBy, stageProbability)
	wireSource := crmcontracts.DealWinProbabilitySource(source)
	d.WinProbability, d.WinProbabilitySource, d.StageWinProbability = &probability, &wireSource, &stageProbability
	setDealEnums(&d, wonReason, lossBasis, motion, priority)

	d.Id = openapi_types.UUID(id)
	pid := openapi_types.UUID(pipelineID)
	d.PipelineId = &pid
	sid := openapi_types.UUID(stageID)
	d.StageId = &sid
	d.CompanyId = uuidPtr(companyID)
	d.ArrSourceOfferId = uuidPtr(arrSource)
	d.MergedIntoId = uuidPtr(mergedInto)
	d.ProjectId = uuidPtr(projectID)
	d.OwnerId = uuidPtr(ownerID)
	d.PartnerCompanyId = uuidPtr(partnerID)
	d.Status = crmcontracts.DealStatus(status)
	setDealDays(&d, workStarts, expectedClose, fxRateDate, waitUntil)
	d.CloseDateProvisional = &closeDateProvisional
	d.WaitEndsAt = pauseEnds
	d.Version = &version
	d.Author = sourceAuthorOf(authorID, authorSeatName, authorName, sourceSystem)
	d.ImportedFrom = provenance.ImportedFrom(sourceSystem)
	stalled := IsStalled(status, d.CreatedAt, d.LastActivityAt, seatTouch, pauseEnds, meetingAhead, time.Now().UTC())
	d.Stalled = &stalled
	d.LastActivityPrecision = occurredday.ClockPrecision[crmcontracts.OccurredPrecision](d.LastActivityAt, lastActivityDay)
	return d, nil
}

// setDealDays maps the four nullable day columns onto their wire dates.
func setDealDays(d *crmcontracts.Deal, workStarts, expectedClose, fxRateDate, waitUntil *time.Time) {
	day := func(v *time.Time) *openapi_types.Date {
		if v == nil {
			return nil
		}
		return &openapi_types.Date{Time: *v}
	}
	d.WorkStartsOn, d.ExpectedCloseDate = day(workStarts), day(expectedClose)
	d.FxRateDate, d.WaitUntil = day(fxRateDate), day(waitUntil)
}

// setDealEnums maps the four nullable enum columns onto their wire types.
func setDealEnums(d *crmcontracts.Deal, wonReason, lossBasis, motion, priority *string) {
	if wonReason != nil {
		reason := crmcontracts.DealWonWithoutContractReason(*wonReason)
		d.WonWithoutContractReason = &reason
	}
	if lossBasis != nil {
		basis := crmcontracts.DealLostReasonBasis(*lossBasis)
		d.LostReasonBasis = &basis
	}
	if motion != nil {
		m := crmcontracts.DealCommercialMotion(*motion)
		d.CommercialMotion = &m
	}
	if priority != nil {
		pr := crmcontracts.DealPriority(*priority)
		d.Priority = &pr
	}
}

// attachModelWritten names the deal's fields a model wrote and nobody edited
// since, for the ONE-deal read: the record page is where a rep checks them.
func attachModelWritten(ctx context.Context, tx pgx.Tx, id ids.DealID, d *crmcontracts.Deal) error {
	var fields []string
	if err := tx.QueryRow(ctx, `SELECT `+storekit.AgentWrittenFieldsSQL(dealTable, "$1::uuid"), id).Scan(&fields); err != nil {
		return fmt.Errorf("deals: reading which fields a model wrote: %w", err)
	}
	if len(fields) > 0 {
		d.AiWrittenFields = &fields
	}
	return nil
}

// withholdModelWritten drops the fields the reader's mask withholds, so the
// list never names a value the reader may not see.
func withholdModelWritten(d *crmcontracts.Deal) {
	if d.AiWrittenFields == nil || d.MaskedFields == nil {
		return
	}
	shown := slices.DeleteFunc(slices.Clone(*d.AiWrittenFields), func(field string) bool {
		return slices.Contains(*d.MaskedFields, field)
	})
	d.AiWrittenFields = nil
	if len(shown) > 0 {
		d.AiWrittenFields = &shown
	}
}
