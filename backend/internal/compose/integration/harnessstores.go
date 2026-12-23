// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/profileverdicts"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/initiatives"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/modules/introductions"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/modules/weeklyplan"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/extprivacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *Env) bindStores(t testing.TB, db *database.DB, data extprivacy.Registry) {
	// A no-op rename: the installation-name edge is compose's, which this package
	// cannot import, and compose's installationname suites prove it.
	// Merge readers use stored plan dates; no current-week calculation is needed.
	e.Contacts = e.Contacts.WithLeadReview(sellerday.LeadReviewTx, sellerday.LeadOrderTx).WithCompanyReferenceCarrier(chatlinks.MoveCompanyRefsTx).
		WithProviderRunReader(integrations.ReadRunForContactTx).
		WithMergeSignalReader(signals.PreviewSignalCarry(nil)).
		WithSignalCarrier(signals.CarryResolutionsTx).
		WithInitiativeCarrier(initiatives.CarryLeadMergeTx).
		WithMergeCommitmentReader(weeklyplan.NewStore(db, nil, Teammates{Service: identity.NewServiceFor(db)}).PreviewCommitmentCarryTx).
		WithMergeNoticeReader(notices.PreviewNoticeCarryTx).
		WithMergeContentReader(e.Activities).
		WithProfileVerdictReader(profileverdicts.MergeReader(db)).
		WithFeedbackCarryReader(ai.NewFeedbackStore(db)).
		// As production wires them: a merge keeps the former owner's access, and
		// carries what consent, introductions, signals and initiatives keep.
		WithGrantCarrier(identity.NewServiceFor(db)).
		WithStopCarrier(consent.NewStore(db)).
		WithSatelliteCarriers(consent.NewStore(db), introductions.NewStore(db, func() time.Time { return clocktest.Now(t) })).
		WithInstallationRenamer(func(context.Context, pgx.Tx, string) error { return nil }).
		WithExtensions(data)
	e.Contracts = ContractsStore(db, e.Deals)
}

// Teammates adapts typed identity reads for both brief and merge checks.
type Teammates struct{ Service *identity.Service }

// SharesLiveTeamWithCaller answers the coaching check for one seat.
func (t Teammates) SharesLiveTeamWithCaller(ctx context.Context, other ids.UUID) (bool, error) {
	return t.Service.SharesLiveTeamWithCaller(ctx, ids.From[ids.UserKind](other))
}

// SharesLiveTeamWithCallerAmong checks several seats in one read.
func (t Teammates) SharesLiveTeamWithCallerAmong(ctx context.Context, others []ids.UUID) ([]ids.UUID, error) {
	return t.Service.SharesLiveTeamWithCallerAmong(ctx, others)
}
