// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefviews

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/meetingbrief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestDealMovementReadUsesBaseLanguageAndPreservesItsSource(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{Name: "Original deal", PipelineID: pipeline, StageID: open, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	stage, err := e.Deals.GetStage(e.Admin(), open)
	if err != nil {
		t.Fatal(err)
	}
	var changed time.Time
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(e.Admin(), `SELECT changed_at FROM deal_stage_history WHERE deal_id = $1`, deal.Id).Scan(&changed)
	}); err != nil {
		t.Fatal(err)
	}
	owner := integration.OwnerConn(t)
	attendee := e.SeedContact(t, "Original contact", &e.Rep1)
	meeting := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Next discussion', $2, 'manual', 'human:x')`, changed.Add(2*time.Hour))
	integration.LinkActivity(t, owner, meeting, "contact", attendee)
	integration.LinkActivity(t, owner, meeting, "deal", ids.UUID(deal.Id))
	seatInRoom(t, owner, e.WS, meeting, attendee)
	prior := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Prior discussion', $2, 'manual', 'human:x')`, changed.Add(-time.Hour))
	integration.LinkActivity(t, owner, prior, "contact", attendee)
	seatInRoom(t, owner, e.WS, prior, attendee)
	seatUserInRoom(t, owner, prior, e.AdminUser)
	service := meetingBriefServiceAt(e, changed.Add(time.Hour))
	for _, tc := range []struct{ language, prefix string }{{"en", "Since then the deal"}, {"de", "Seitdem ist der Deal"}, {"vi", "Kể từ đó, deal"}} {
		integration.SetBaseLanguage(e.Admin(), t, e.Pool, tc.language)
		stageName := stageNameIn(t, stage, tc.language)
		brief, err := service.Get(e.Admin(), meeting)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, section := range brief.Sections {
			if section.Kind != "what_changed" {
				continue
			}
			for _, sentence := range section.Sentences {
				if strings.HasPrefix(sentence.Text, tc.prefix) && strings.Contains(sentence.Text, stageName) {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("%s service omitted localized movement: %+v", tc.language, brief.Sections)
		}
		if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
			moves, _, err := meetingbrief.ReadDealMovesForTest(e.Admin(), tx, ids.UUID(deal.Id), changed.Add(-time.Hour), changed.Add(time.Hour), tc.language)
			if err != nil {
				return err
			}
			if len(moves) != 1 || moves[0].DealID != ids.UUID(deal.Id).String() || !moves[0].At.Equal(changed) || !strings.HasPrefix(moves[0].Text, tc.prefix) || !strings.Contains(moves[0].Text, stageName) {
				t.Fatalf("%s moved source or missed language: %+v", tc.language, moves)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// stageNameIn is the stage's name as a reader of language sees it: a seeded
// stage carries its own translation, and English is the stored name.
func stageNameIn(t *testing.T, stage commonapi.Stage, language string) string {
	t.Helper()
	if language == "en" {
		return stage.Name
	}
	if stage.NameTranslations == nil {
		t.Fatalf("seeded stage %q carries no translations", stage.Name)
	}
	byLanguage := map[string]*string{"de": stage.NameTranslations.De, "vi": stage.NameTranslations.Vi}
	name := byLanguage[language]
	if name == nil {
		t.Fatalf("seeded stage %q carries no %s name", stage.Name, language)
	}
	return *name
}
