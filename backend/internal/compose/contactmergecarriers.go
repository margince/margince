// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/profileverdicts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/extprivacy"
)

// contactMergeDoor is a contacts door that merges or promotes: the HTTP
// handlers, the agent provider and the store the case seam calls.
type contactMergeDoor[T any] interface {
	WithCompanyReferenceCarrier(contacts.CompanyReferenceCarrier) T
	WithStopCarrier(carrier contacts.StopCarrier) T
	WithSatelliteCarriers(consent contacts.ConsentSatelliteCarrier, intros contacts.IntroCarrier) T
	WithGrantCarrier(carrier contacts.GrantCarrier) T
	WithParticipantRosterReader(read contacts.ParticipantRosterReader) T
	WithProviderRunReader(read contacts.ProviderRunReader) T
	WithMergeSignalReader(read contacts.MergeSignalReader) T
	WithSignalCarrier(carry contacts.SignalCarrier) T
	WithInitiativeCarrier(carry contacts.InitiativeCarrier) T
	WithMergeCommitmentReader(read contacts.MergeCommitmentReader) T
	WithMergeNoticeReader(read contacts.MergeNoticeReader) T
	WithMergeContentReader(read contacts.MergeContentReader) T
	WithProfileVerdictReader(read contacts.ProfileVerdictReader) T
	WithFeedbackCarryReader(reader contacts.FeedbackCarryReader) T
	WithExtensions(r extprivacy.Registry) T
	WithSenderStamp(stamp contacts.SenderStamp) T
	WithParticipantCohortFiler(file contacts.ParticipantCohortFiler) T
	WithPromotionWitness(witness contacts.PromotionWitness) T
}

// withContactMergeCarriers wires every edge a contact merge carries or
// previews over. Each merging door takes them here, so a door cannot merge
// with a carrier the others have; an unwired carrier refuses the merge.
func withContactMergeCarriers[T contactMergeDoor[T]](db *database.DB, door T) T {
	pool := db.Pool()
	return door.WithCompanyReferenceCarrier(chatlinks.MoveCompanyRefsTx).
		WithStopCarrier(consent.NewStore(db)).
		WithSatelliteCarriers(consent.NewStore(db), introductions.NewStore(db, time.Now)).
		WithGrantCarrier(identityServiceFor(db)).
		WithParticipantRosterReader(activities.EnsureParticipantRosterVisibleTx).
		WithProviderRunReader(integrations.ReadRunForContactTx).
		WithMergeSignalReader(signals.PreviewSignalCarry(signalSummaryWords)).
		WithSignalCarrier(signals.CarryResolutionsTx).
		WithInitiativeCarrier(initiatives.CarryLeadMergeTx).
		WithMergeCommitmentReader(WeeklyPlanStore(pool).PreviewCommitmentCarryTx).
		WithMergeNoticeReader(notices.PreviewNoticeCarryTx).
		WithMergeContentReader(activities.NewStore(db)).
		WithProfileVerdictReader(profileverdicts.MergeReader(db)).
		WithFeedbackCarryReader(ai.NewFeedbackStore(db)).
		WithExtensions(ExtensionData()).
		WithSenderStamp(activities.StampProvenSendersTx).
		WithParticipantCohortFiler(contactParticipantFiler(db)).
		WithPromotionWitness(NewInitiativeStore(pool))
}

func contactParticipantFiler(db *database.DB) contacts.ParticipantCohortFiler {
	return capture.ContactParticipantFiling{Authority: identityServiceFor(db)}.FileTx
}
