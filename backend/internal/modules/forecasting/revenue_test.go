// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package forecasting

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	reportsapi "github.com/margince/margince/backend/internal/contracts/reports"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestRevenueJSONAndCSVShareTheReadersExactAmounts(t *testing.T) {
	month := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	report := reportsapi.RevenueByMonth{BaseCurrency: "EUR", Months: []openapi_types.Date{{Time: month}}, Totals: []int64{10001}, Rows: []reportsapi.MonthlyRevenueDeal{{DealId: commonapi.Id(ids.NewV7()), Name: "=unsafe formula", Status: "won", Amounts: []int64{10001}, CloseDateUsed: true}}, CannotSpread: []reportsapi.MonthlyRevenueDeal{}}
	handlers := (Handlers{}).WithRevenueReader(func(context.Context, *time.Time, *time.Time, Scope) (reportsapi.RevenueByMonth, error) {
		return report, nil
	})
	jsonResponse := httptest.NewRecorder()
	handlers.GetRevenueByMonth(jsonResponse, httptest.NewRequest("GET", "/forecast/revenue-by-month", nil), reportsapi.GetRevenueByMonthParams{})
	var jsonReport reportsapi.RevenueByMonth
	if err := json.Unmarshal(jsonResponse.Body.Bytes(), &jsonReport); err != nil {
		t.Fatal(err)
	}
	csvResponse := httptest.NewRecorder()
	format := reportsapi.GetRevenueByMonthParamsFormatCsv
	handlers.GetRevenueByMonth(csvResponse, httptest.NewRequest("GET", "/forecast/revenue-by-month?format=csv", nil), reportsapi.GetRevenueByMonthParams{Format: &format})
	records, err := csv.NewReader(strings.NewReader(csvResponse.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if jsonReport.Totals[0] != 10001 || records[1][4] != "100.01" || records[2][4] != "100.01" {
		t.Fatalf("JSON/CSV mismatch: %+v / %v", jsonReport, records)
	}
	if records[1][0] == "=unsafe formula" {
		t.Fatal("a deal name became a spreadsheet formula")
	}
	if records[1][2] != "start not set, close date used" {
		t.Fatal("CSV lost the fallback start basis")
	}
}
