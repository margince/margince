// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package search

import (
	"slices"
	"testing"
)

// An activity_link arm hitLinkOrder does not rank is a record an activity hit
// can never name, so the two must hold the same record types.
func TestHitLinkOrderRanksEveryLinkArm(t *testing.T) {
	t.Parallel()
	arms := make([]string, 0, len(activityLinkArms))
	for _, arm := range activityLinkArms {
		arms = append(arms, arm.entity)
	}
	ranked := slices.Clone(hitLinkOrder)
	slices.Sort(arms)
	slices.Sort(ranked)
	if !slices.Equal(arms, ranked) {
		t.Errorf("hitLinkOrder ranks %v, and activity_link reaches %v", hitLinkOrder, arms)
	}
}
