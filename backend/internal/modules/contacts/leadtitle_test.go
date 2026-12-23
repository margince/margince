// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"
)

func TestLeadRoleCountsOnceAndBelongsToTheLead(t *testing.T) {
	for _, tc := range []struct {
		title  string
		points int
		factor string
	}{
		{"Executive Assistant to Chief Executive Officer", 0, ""},
		{"Assistant to the CEO", 0, ""},
		{"Chief of Staff", 0, ""},
		{"Studio", 0, ""},
		{"Restaurant Owner", 15, "decision_maker_title"},
		{"Agency Owner", 15, "decision_maker_title"},
		{"Partner & Owner", 15, "decision_maker_title"},
		{"Manager / Owner", 15, "decision_maker_title"},
		{"Process Owner", 0, ""},
		{"Product Owner & CEO", 15, "decision_maker_title"},
		{"CEO, former VP Sales", 15, "decision_maker_title"},
		{"Founder | former consultant", 15, "decision_maker_title"},
		{"Former CEO", 0, ""},
		{"Retired director / manager", 5, "manager_title"},
		{"EA to the CEO", 0, ""},
		{"PA to the Managing Director", 0, ""},
		{"CCO", 15, "decision_maker_title"},
		{"Cofounder", 15, "decision_maker_title"},
		{"President and Owner", 15, "decision_maker_title"},
		{"Small Business Owner", 15, "decision_maker_title"},
		{"Vertriebsleiterin", 10, "department_lead_title"},
		{"Projektleiter", 5, "manager_title"},
		{"Product Owner", 5, "manager_title"},
		{"Business Development Manager", 5, "manager_title"},
		{"Head of Sales", 10, "department_lead_title"},
		{"Operations Director", 10, "department_lead_title"},
		{"Geschäftsführerin / Managing Director", 15, "decision_maker_title"},
		{"Co-founder & CTO", 15, "decision_maker_title"},
		{"Managing Partner", 15, "decision_maker_title"},
		{"Inhaber", 15, "decision_maker_title"},
		{"Inhaberin / Geschäftsführerin", 15, "decision_maker_title"},
		{"Firmeninhaber", 15, "decision_maker_title"},
		{"Vorstand", 15, "decision_maker_title"},
		{"Vorstandsvorsitzender", 15, "decision_maker_title"},
		{"Geschäftsführender Gesellschafter", 15, "decision_maker_title"},
		{"Gründerin", 15, "decision_maker_title"},
		{"Executive Director", 15, "decision_maker_title"},
		{"Chairman", 15, "decision_maker_title"},
		{"Giám đốc", 15, "decision_maker_title"},
		{"GIÁM ĐỐC", 15, "decision_maker_title"},
		{"Giám đốc điều hành", 15, "decision_maker_title"},
		{"Giám đốc / Nhà sáng lập", 15, "decision_maker_title"},
		{"Tổng Giám đốc", 15, "decision_maker_title"},
		{"Phó Tổng Giám đốc", 15, "decision_maker_title"},
		{"Chủ tịch HĐQT", 15, "decision_maker_title"},
		{"Chủ doanh nghiệp", 15, "decision_maker_title"},
		{"Giám đốc kinh doanh", 10, "department_lead_title"},
		{"Phó giám đốc", 10, "department_lead_title"},
		{"Trưởng phòng nhân sự", 10, "department_lead_title"},
		{"Quản lý dự án", 5, "manager_title"},
		{"Budget Owner", 0, ""},
		{"Process Owner & Data Owner", 0, ""},
		{"Product Owner & Process Owner", 5, "manager_title"},
		{"Data Owner & Risk Owner & Cost Owner & Tool Owner & Data Owner", 0, ""},
		{"Technical Owner", 0, ""},
		{"Geschäftsführer, Trainer & Referent", 15, "decision_maker_title"},
		{"Referent der Geschäftsführung", 0, ""},
		{"Referentin des Vorstands", 0, ""},
		{"Mitglied des Vorstands", 15, "decision_maker_title"},
		{"Giám đốc - ABC Company", 15, "decision_maker_title"},
		{"Giám đốc (Hà Nội)", 15, "decision_maker_title"},
		{"Former CTO - now CEO", 15, "decision_maker_title"},
		{"Vice-President", 15, "decision_maker_title"},
		{"Assistant Executive Director", 15, "decision_maker_title"},
		{"Assistant Sales Director", 10, "department_lead_title"},
		{"Nguyên Trưởng phòng", 0, ""},
		{"Category Owner", 0, ""},
		{"Risk Owner / Control Owner", 0, ""},
		{"Product Owner, Process Owner", 5, "manager_title"},
		{"Bakery Owner", 15, "decision_maker_title"},
		{"Assistant Director", 10, "department_lead_title"},
		{"Assistant Vice President", 15, "decision_maker_title"},
		{"Assistant Managing Director", 15, "decision_maker_title"},
		{"Assistant Manager", 0, ""},
		{"Executive Assistant, Managing Director", 0, ""},
		{"Assistant to the Director", 0, ""},
		{"Assistentin der Geschäftsführung", 0, ""},
		{"Assistenz Vorstand", 0, ""},
		{"Trợ lý Giám đốc", 0, ""},
		{"Thư ký Tổng Giám đốc", 0, ""},
		{"Non-Executive Director", 10, "department_lead_title"},
		{"Ehemaliger Vorstand", 0, ""},
		{"Nguyên Giám đốc", 0, ""},
		{"Kontoinhaber", 0, ""},
		{norm.NFD.String("Giám đốc"), 15, "decision_maker_title"},
	} {
		got := ScoreLeadDetail(tc.title, SourceIntentNeutral, nil, time.Time{})
		if got.Score != tc.points || len(got.Factors) > 1 || (len(got.Factors) == 1 && got.Factors[0].Factor != tc.factor) {
			t.Errorf("%q scored %+v", tc.title, got)
		}
	}
}
