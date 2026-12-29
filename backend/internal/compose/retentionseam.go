// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The nightly retention service and the seams it owes, assembled in one place.
//
// privacy.NewRetentionService builds a service that can evaluate policies; it
// cannot, on its own, finish what its destructive actions promise. Two of those
// obligations live in other modules — the relationship fold in search, the
// provider-original purge in capture — and a module never imports a sibling, so
// each arrives as a function this file injects.
//
// It is one assembler rather than a builder each caller runs so that adding a
// seam is one edit rather than a hunt: six integration tests each wired their
// own service before this, and one of them claimed to be "wired exactly as the
// worker wires it" — a claim that had to be re-earned by hand every time and
// would have gone false without failing.
//
// Why the two seams are not equivalent is on privacy.RawCapturePurger, beside
// the type that carries the obligation.

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/margince/margince/backend/internal/compose/sellerday"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/automation"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/modules/webhooks"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// init binds the event types the deal check reads to the outbox writer, from
// the list the retention read keeps.
func init() {
	storekit.UseAssuranceInputTypes(assurance.MarkingEventTypes())
}

// NewRetentionServiceFor assembles the retention service for one database
// binding, with every seam its actions depend on.
//
// blob may be nil in a deployment with no object store, where no attachment
// object can exist for the erase action to purge. The other two seams have no
// such "there is nothing to do" case and are always wired.
func NewRetentionServiceFor(db *database.DB, blob blobstore.Store, log *slog.Logger) *privacy.RetentionService {
	return privacy.NewRetentionService(db, blob, log, RawCapturePurgerFor(db)).
		WithCountry(identity.CountryForDecision).
		WithOutboxReaders(storekit.OutboxReaders{
			UnreadTypes: assurance.MarkingEventTypes(), NeededBy: []func(string) string{automation.RetryableTriggerSQL},
		}).
		WithCallPrunes(ai.PruneEmbedCallsTx, ai.PruneAnswerCallsTx).WithOperationalPrunes(privacy.OperationalPrune{
		Name: "automation runs that changed nothing", Days: automation.NoEffectRunDays, Remove: automation.PruneNoEffectRunsTx,
	}).
		WithExtensions(ExtensionData()).
		WithEdgeInvalidator(search.RecomputeEdgesForActivities).WithEdgeWithdrawal(search.RecomputeEdgesForWithdrawnActivities)
}

// RawCapturePurgerFor is capture's purge, as the seam privacy erases through.
//
// THREE paths destroy an activity's content and every one of them needs it: the
// nightly erase action, a statutory floor expiring, and a controller's release. Each is reached without an Art. 17 request, so none can
// lean on the contact-scoped purge the erasure cascade does — and a path wired
// without it destroys the parsed text while the verbatim original stands,
// joined on the pair the erasure deliberately keeps, and an Art. 15 export
// serves it back.
//
// The join those rows are found by belongs to capture, which writes them. A
// copy of it in privacy would be a second answer to the same question, and the
// half that drifted would leave originals behind while reporting success.
//
// The voice samples read from sent mail are copies of the same text, owned by
// ai. They ride this seam so every path that destroys the original empties them.
func RawCapturePurgerFor(db *database.DB) privacy.RawCapturePurger {
	return capturedTextPurger{PendingStore: capture.NewPendingStore(db), db: db}
}

// capturedTextPurger is capture's purge plus the copies ai holds.
type capturedTextPurger struct {
	*capture.PendingStore
	db *database.DB
}

// PurgeRawCaptureTx marks unchecked legacy mail as unreadable for the
// calendar-method re-read, then destroys the originals.
func (p capturedTextPurger) PurgeRawCaptureTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error {
	if err := activities.MarkCalendarMethodsUnreadableTx(ctx, tx, activityIDs); err != nil {
		return err
	}
	return p.PendingStore.PurgeRawCaptureTx(ctx, tx, activityIDs)
}

// PurgeTextCopiesTx empties the voice samples read from the activities.
func (capturedTextPurger) PurgeTextCopiesTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error {
	if err := sellerday.EraseAdviceCopiesTx(ctx, tx, "activity", activityIDs); err != nil {
		return err
	}
	return ai.EraseSamplesCopiedFromTx(ctx, tx, activityIDs, time.Now().UTC())
}

// PurgeTextNamingTx empties the voice samples that name an erased subject.
func (capturedTextPurger) PurgeTextNamingTx(ctx context.Context, tx pgx.Tx, fullName string, emails []string) error {
	return ai.EraseSamplesNamingTx(ctx, tx, fullName, emails, time.Now().UTC())
}

// DeliveryCopiesPastTx pages the webhook bodies whose delivery ended before cutoff.
func (capturedTextPurger) DeliveryCopiesPastTx(ctx context.Context, tx pgx.Tx, cutoff time.Time, after ids.UUID, limit int) ([]privacy.RecordCopy, error) {
	bodies, err := webhooks.DeliveryBodiesPastTx(ctx, tx, cutoff, after, limit)
	if err != nil {
		return nil, err
	}
	copies := make([]privacy.RecordCopy, len(bodies))
	for i, body := range bodies {
		copies[i] = privacy.RecordCopy{ID: body.ID, EntityType: body.EntityType, EntityID: body.EntityID}
	}
	return copies, nil
}

// ClearDeliveryCopiesTx empties those bodies.
func (capturedTextPurger) ClearDeliveryCopiesTx(ctx context.Context, tx pgx.Tx, deliveries []ids.UUID) error {
	return webhooks.ClearDeliveryBodiesTx(ctx, tx, deliveries)
}

// ScrubDeliveryCopiesTx empties the bodies rendered from erased records.
func (capturedTextPurger) ScrubDeliveryCopiesTx(ctx context.Context, tx pgx.Tx, entityType string, records []ids.UUID) error {
	if err := sellerday.EraseAdviceCopiesTx(ctx, tx, entityType, records); err != nil {
		return err
	}
	return webhooks.ScrubSubjectDeliveriesTx(ctx, tx, entityType, records)
}

func eraserWithGraph(db *database.DB) *privacy.Eraser {
	return privacy.NewEraser(db).WithEdgeInvalidator(search.RecomputeEdgesForActivities).WithEdgeWithdrawal(search.RecomputeEdgesForWithdrawnActivities).WithExtensions(ExtensionData())
}

// ComposedEraser is the eraser an Art. 17 erasure runs through, with every
// seam it needs to destroy the bytes behind the rows: the object store and
// capture's raw-capture purge. blob may be nil in a deployment that configured
// none.
func ComposedEraser(pool *pgxpool.Pool, blob blobstore.Store) *privacy.Eraser {
	db := InstallationDB(pool)
	return eraserWithGraph(db).WithCountry(identity.CountryForDecision).WithBlobstore(blob).WithRawCapturePurger(RawCapturePurgerFor(db))
}
