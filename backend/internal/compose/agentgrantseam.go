// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/compose/overnightnotice"
	"github.com/margince/margince/backend/internal/compose/standinganswers"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database"
)

// newAgentGrantStore is the store of the members' standing overnight answers.
func newAgentGrantStore(db *database.DB) standinganswers.Store {
	return standinganswers.New(db, grantableAgentNames())
}

// grantableAgentNames is the catalog a rep may be asked about, by name.
//
// It reads the JOINED catalog rather than runner.Catalog() directly, so the
// question a rep is asked is about the agents this build actually schedules —
// the same list the nightly fan-out walks. Two spellings would let the product
// ask for authority over an agent that never runs, or run one nobody was asked
// about.
func grantableAgentNames() []string {
	specs := mustScheduledAgents()
	names := make([]string, 0, len(specs))
	for _, spec := range specs {
		names = append(names, spec.Name)
	}
	return append(names, homeReviewSpec().Name)
}

// tellStopped tells members whose standing yes no longer runs. It is here because
// this pass is what skips them.
func (s *RunnerService) tellStopped(ctx context.Context, now time.Time) error {
	specs := grantableAgentNames()
	if !s.features.coreFeatures.Enabled(commonapi.CoreFeatureHome) {
		specs = slices.DeleteFunc(specs, func(spec string) bool { return spec == homeReviewSpec().Name })
	}
	return overnightnotice.Teller{DB: InstallationDB(s.pool), Specs: specs, StageMail: stageNoticeMailTx}.Tell(ctx, now)
}
