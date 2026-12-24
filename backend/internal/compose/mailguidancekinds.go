// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"slices"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// localKinds are the kinds of mail a local answer's work label stands for.
var localKinds = map[string][]string{
	mailAutomation:          {"notification", "schedule", "delivered"},
	mailSpam:                {ownerMarketingTopic, "cold"},
	ownerMarketingTopic:     {ownerMarketingTopic, "cold"},
	mailNoise:               {ownerSocialTopic, ownerOtherTopic},
	confidentialityPersonal: {confidentialityPersonal},
	ownerWorkLabel:          {mailBusinessTopic, "assignment", confidentialityLegal, ownerFinanceTopic, confidentialityPersonnel},
}

// kindsOverrule says whether the reader's kinds contradict a local answer. A not-work
// answer is reviewed when its kinds count as business, a work answer when they do not.
// A contact's own owed verdict is never reviewed.
func kindsOverrule(g *ai.Guidance, s activities.MailSnapshot, local mailResult) bool {
	if s.ReviewedOwed && s.Owed == activities.OwedVerdictAsksUs {
		return false
	}
	business, notBusiness := g.Kinds()
	against := business
	if local.Assessment.Work == ownerWorkLabel {
		against = notBusiness
	}
	return slices.ContainsFunc(localKinds[local.Assessment.Work], func(k string) bool { return slices.Contains(against, k) })
}
