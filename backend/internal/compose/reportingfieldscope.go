// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
)

func reportingDealFields(metric crmcontracts.ReportingMetricID) []string {
	fields := []string{reportingName, fieldOwnerID, "pipeline_id", "stage_id", reportingStatusField}
	switch metric {
	case reportingBookingsWon, reportingBookingsMix:
		fields = append(fields, "closed_at", "amount_minor", reportingCurrency)
	case reportingClosedWinRate:
		fields = append(fields, "closed_at")
	case reportingQualifiedPipelineCreated:
		fields = append(fields, "amount_minor", reportingCurrency)
	case reportingQualifiedOpportunitiesCreated:
		// A count reads no amount.
	case reportingStageAge:
		fields = append(fields, "created_at", "expected_close_date")
	case reportingStageConversion:
		// The cohort serves and groups by the fields above and reads no
		// amount, currency or date of the deal.
	case reportingPartnerPipeline:
		fields = append(fields, fieldCreatedAt, reportingAmountField, reportingCurrency, reportingPartnerField, "partner_attribution")
	case reportingPartnerWon:
		fields = append(fields, "closed_at", reportingAmountField, reportingCurrency, reportingPartnerField, "partner_attribution")
	default:
		fields = append(fields, "amount_minor", reportingCurrency, "expected_close_date", "win_probability")
	}
	return fields
}

func reportingFieldScope(ctx context.Context, tx pgx.Tx, object, alias string, fields []string, b *reportingBindings) (string, bool, error) {
	clause := sqlUnnarrowed
	withheld := false
	var clauseSb33 strings.Builder
	for _, field := range fields {
		predicate, masked, err := auth.MaskExcludedClause(ctx, tx, object, field, alias, b.arg)
		if err != nil {
			return "", false, err
		}
		if masked && predicate != "" {
			clauseSb33.WriteString(" AND " + predicate)
			withheld = true
		}
	}
	clause += clauseSb33.String()
	return clause, withheld, nil
}

// reportingFieldsMasked reports whether a mask withholds any of the fields on
// some row, which is when reportingFieldScope reports a withheld reading.
func reportingFieldsMasked(ctx context.Context, object string, fields []string) (bool, error) {
	for _, field := range fields {
		masked, err := auth.MasksAnyRowOf(ctx, object, field)
		if masked || err != nil {
			return masked, err
		}
	}
	return false, nil
}

func reportingMeetingFields() []string {
	return []string{"meeting_status", "scheduled_start_at", "host_user_id", reportingSubject}
}
