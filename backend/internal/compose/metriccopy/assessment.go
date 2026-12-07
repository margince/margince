// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package metriccopy

import "github.com/margince/margince/backend/internal/shared/kernel/langcopy"

// AssessmentLabels name the forecast figures the sales review's assessment
// reads, by the cell they fill.
var AssessmentLabels = map[string]langcopy.Phrase{
	"range_low":       {En: "Modeled quarter range, low", De: "Modellierte Quartalsspanne, unten", Vi: "Khoảng dự báo quý, thấp"},
	"range_high":      {En: "Modeled quarter range, high", De: "Modellierte Quartalsspanne, oben", Vi: "Khoảng dự báo quý, cao"},
	"target_status":   {En: "Target comparison", De: "Zielvergleich", Vi: "So sánh mục tiêu"},
	"target":          {En: "Sales target", De: "Umsatzziel", Vi: "Mục tiêu doanh số"},
	"remaining":       {En: "Sales still needed to reach target", De: "Noch fehlender Umsatz zum Ziel", Vi: "Doanh số còn thiếu để đạt mục tiêu"},
	"gap":             {En: "Target less forecast total", De: "Ziel abzüglich Prognose", Vi: "Mục tiêu trừ dự báo"},
	"period_pipeline": {En: "Open pipeline eligible to close this quarter", De: "Offene Pipeline mit Abschluss in diesem Quartal", Vi: "Pipeline mở dự kiến chốt trong quý"},
	"basis":           {En: "Forecast total basis", De: "Grundlage der Prognose", Vi: "Cơ sở dự báo"},
	"call":            {En: "Manager forecast", De: "Einschätzung der Führungskraft", Vi: "Nhận định của quản lý"},
	"eligible":        {En: "Deals eligible this quarter", De: "Für dieses Quartal berücksichtigte Deals", Vi: "Deal trong quý"},
	"included":        {En: "Deals included in totals", De: "In Summen enthaltene Deals", Vi: "Deal được tính vào tổng"},
	"fx_missing":      {En: "Deals missing an exchange rate", De: "Deals ohne Wechselkurs", Vi: "Deal thiếu tỷ giá"},
}

// AssessmentBasis names what a forecast total is built from.
var AssessmentBasis = map[string]langcopy.Phrase{
	"likely":           {En: "Won sales plus Likely deals", De: "Gewonnener Umsatz plus wahrscheinliche Deals", Vi: "Doanh số đã chốt cộng các deal có khả năng cao"},
	"qualified_likely": {En: "Won sales plus qualified Likely deals", De: "Gewonnener Umsatz plus qualifizierte wahrscheinliche Deals", Vi: "Doanh số đã chốt cộng các deal có khả năng cao đủ điều kiện"},
	"weighted":         {En: "Weighted estimate", De: "Gewichtete Schätzung", Vi: "Ước tính có trọng số"},
}

// AssessmentTargetStatus says how the quarter stands against a sales target.
var AssessmentTargetStatus = map[string]langcopy.Phrase{
	"no_target":      {En: "No sales target is set for this quarter", De: "Für dieses Quartal ist kein Umsatzziel gesetzt", Vi: "Chưa đặt mục tiêu doanh số cho quý này"},
	"target_reached": {En: "The sales target has been reached", De: "Das Umsatzziel wurde erreicht", Vi: "Đã đạt mục tiêu doanh số"},
	"compared":       {En: "A matching sales target is available", De: "Ein passendes Umsatzziel ist verfügbar", Vi: "Có mục tiêu doanh số phù hợp"},
	"unmatched":      {En: "No matching target comparison is available", De: "Kein passender Zielvergleich verfügbar", Vi: "Không có so sánh mục tiêu phù hợp"},
}

// AssessmentWork names the work figures the assessment reads.
var AssessmentWork = struct{ Upcoming langcopy.Phrase }{
	Upcoming: langcopy.Phrase{En: "Meetings booked in the next 14 days", De: "Gebuchte Termine in den nächsten 14 Tagen", Vi: "Cuộc họp đã đặt trong 14 ngày tới"},
}
