// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package forecasting

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/platform/database/rowvalue"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// RevenueReader reads monthly revenue under the forecasting scope and privacy rules.
type RevenueReader func(context.Context, *time.Time, *time.Time, Scope) (reportsapi.RevenueByMonth, error)

// WithRevenueReader connects the shared monthly revenue engine.
func (h Handlers) WithRevenueReader(read RevenueReader) Handlers { h.revenue = read; return h }

// GetRevenueByMonth serves monthly revenue as JSON or CSV.
func (h Handlers) GetRevenueByMonth(w http.ResponseWriter, r *http.Request, params reportsapi.GetRevenueByMonthParams) {
	if h.revenue == nil {
		httperr.Write(w, r, apperrors.ErrPermissionDenied)
		return
	}
	var from, to *time.Time
	if params.From != nil {
		from = &params.From.Time
	}
	if params.To != nil {
		to = &params.To.Time
	}
	var spelled string
	if params.ScopeKind != nil {
		spelled = string(*params.ScopeKind)
	}
	scope, err := readScope(spelled, params.ScopeId)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.revenue(r.Context(), from, to, scope)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	if params.Format == nil || *params.Format != "csv" {
		httperr.WriteJSON(w, http.StatusOK, out)
		return
	}
	raw, csvErr := revenueCSV(out)
	if csvErr != nil {
		httperr.Write(w, r, csvErr)
		return
	}
	httperr.Download{ContentType: "text/csv; charset=utf-8", Filename: "revenue-by-month.csv", Size: int64(len(raw))}.WriteHeaders(w)
	if _, writeErr := w.Write(raw); writeErr != nil {
		slog.WarnContext(r.Context(), "writing monthly revenue CSV", "error", writeErr)
	}
}

func revenueCSV(report reportsapi.RevenueByMonth) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	var recordErr error
	write := func(record []string) {
		if recordErr != nil {
			return
		}
		for len(record) < 4+len(report.Months) {
			record = append(record, "")
		}
		recordErr = writer.Write(record)
	}
	header := []string{"Deal", "Status", "Basis", "Currency"}
	for _, month := range report.Months {
		header = append(header, month.Format("2006-01"))
	}
	write(header)
	for _, row := range report.Rows {
		basis := "work start"
		if row.CloseDateUsed {
			basis = "start not set, close date used"
		}
		record := []string{rowvalue.CSVScalar(row.Name), string(row.Status), basis, report.BaseCurrency}
		for _, amount := range row.Amounts {
			record = append(record, values.MajorUnits(amount, report.BaseCurrency))
		}
		write(record)
	}
	total := []string{"Total", "", "", report.BaseCurrency}
	for _, amount := range report.Totals {
		total = append(total, values.MajorUnits(amount, report.BaseCurrency))
	}
	write(total)
	write([]string{"Cannot be spread", "Reason", "Contract total", "Currency"})
	if report.CannotSpreadCount != nil && *report.CannotSpreadCount > len(report.CannotSpread) {
		write([]string{fmt.Sprintf("Showing %d of %d deals that cannot be spread", len(report.CannotSpread), *report.CannotSpreadCount)})
	}
	for _, row := range report.CannotSpread {
		amount := ""
		if row.AmountMinor != nil {
			amount = values.MajorUnits(*row.AmountMinor, report.BaseCurrency)
		}
		reason := ""
		if row.Reason != nil {
			reason = string(*row.Reason)
			if reason == "no_lines" {
				reason = "Billing is not filled in yet"
			}
		}
		write([]string{rowvalue.CSVScalar(row.Name), reason, amount, report.BaseCurrency})
	}
	writer.Flush()
	if recordErr != nil {
		return nil, recordErr
	}
	return buffer.Bytes(), writer.Error()
}
