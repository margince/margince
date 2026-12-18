// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package crm

// Released extensions name these values bare; the generator prefixes them once another enum here shares one.
const (
	Active             = PartnerStageMeaningActive
	Candidate          = PartnerStageMeaningCandidate
	Dormant            = PartnerStageMeaningDormant
	Ended              = PartnerStageMeaningEnded
	Ready              = PartnerStageMeaningReady
	Signed             = PartnerStageMeaningSigned
	Complete           = BodyCompletenessComplete
	DealRoomEngagement = SignalSourceChannelDealRoomEngagement
	Decide             = TaskTypeDecide
	Derived            = SignalSourceChannelDerived
	Do                 = TaskTypeDo
	Forwarded          = BodyCompletenessForwarded
	Inbound            = SignalSourceChannelInbound
	Meet               = TaskTypeMeet
	Moderate           = RelationshipStrengthBucketModerate
	None               = RelationshipStrengthBucketNone
	Partial            = BodyCompletenessPartial
	ReachOut           = TaskTypeReachOut
	Reply              = TaskTypeReply
	Review             = TaskTypeReview
	Social             = SignalSourceChannelSocial
	Strong             = RelationshipStrengthBucketStrong
	Unassessed         = BodyCompletenessUnassessed
	Unreadable         = BodyCompletenessUnreadable
	Unverifiable       = BodyCompletenessUnverifiable
	Weak               = RelationshipStrengthBucketWeak
	Web                = SignalSourceChannelWeb
)
