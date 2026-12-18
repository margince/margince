// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func carriesTakeOverParts(rec connector.NormalizedRecord, fields ActivityFields) bool {
	return fields.Kind == kindEmail && rec.NaturalKey.SourceSystem == connector.EmailSourceSystem && len(rec.Parts) > 0
}

func (s *Sink) takeOverPartsToPrestageTx(ctx context.Context, tx pgx.Tx, rec connector.NormalizedRecord, fields ActivityFields) ([]connector.Part, error) {
	if s.takeOverAsserted == nil || !carriesTakeOverParts(rec, fields) {
		return nil, nil
	}
	id, found, err := s.activityHoldingStatedIdentity(ctx, tx, rec)
	if err != nil || !found {
		return nil, err
	}
	by, asserted, err := assertedIncumbent(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if !asserted {
		if s.proveTakeOver == nil || by != capturedByFor(ctx, rec) {
			return nil, nil
		}
		taken, err := s.proveTakeOver(ctx, tx, id, by, false)
		if err != nil || !taken {
			return nil, err
		}
	}
	return s.missingTakeOverPartsTx(ctx, tx, id, rec, fields)
}

func (s *Sink) missingTakeOverPartsTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields) ([]connector.Part, error) {
	missing, err := s.files.MissingMailParts(ctx, tx, id, fileSourceFor(rec, fields), capturedFilesOf(rec.Parts))
	if err != nil || len(missing) == 0 {
		return nil, err
	}
	parts := slices.DeleteFunc(slices.Clone(rec.Parts), func(part connector.Part) bool {
		return !slices.Contains(missing, partIdentity(part.Ordinal))
	})
	return parts, nil
}

func (s *Sink) repairTakeOverParts(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields, by string) error {
	if s.files == nil || s.proveTakeOver == nil || !carriesTakeOverParts(rec, fields) || by != capturedByFor(ctx, rec) {
		return nil
	}
	taken, err := s.proveTakeOver(ctx, tx, id, by, false)
	if err != nil || !taken {
		return err
	}
	taken, err = s.proveTakeOver(ctx, tx, id, by, true)
	if err != nil || !taken {
		return err
	}
	return s.keepTakeOverParts(ctx, tx, id, rec, fields)
}

func (s *Sink) keepTakeOverParts(ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, fields ActivityFields) error {
	if s.files == nil || !carriesTakeOverParts(rec, fields) {
		return nil
	}
	missing, err := s.missingTakeOverPartsTx(ctx, tx, id, rec, fields)
	if err != nil || len(missing) == 0 {
		return err
	}
	rec.Parts = missing
	_, _, err = s.keepParts(ctx, tx, id, rec, fields)
	return err
}

func (s *Sink) finishTakeOver(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	rec connector.NormalizedRecord, fields ActivityFields, birth birthDecision, memberBound bool,
) error {
	if err := s.keepTakeOverParts(ctx, tx, id, rec, fields); err != nil {
		return err
	}
	if err := s.logPartDrops(ctx, tx, rec); err != nil {
		return err
	}
	if err := s.recordThisImport(ctx, tx, id, rec, fields, birth, memberBound); err != nil {
		return err
	}
	if err := s.joinThread(ctx, tx, id, rec, false); err != nil {
		return err
	}
	_, err := s.stampLaterGuests(ctx, tx, id, rec)
	return err
}
