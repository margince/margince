// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// HomeSession keeps proposals out of the public approval inbox. It holds
// one pending layout, and a restart cancels it. The layout revision is the
// durable single-use guard, checked and advanced by the same SQL statement.
type HomeSession struct {
	*agents.Registry
	changes *layoutApprovals
}

type layoutApprovals struct {
	agents.Approvals
	evaluation homeEvaluation
	mu         sync.Mutex
	now        func() time.Time
	proposal   layoutProposal
}

type layoutProposal struct {
	id             ids.ApprovalID
	reader, client ids.UUID
	hash           string
	expires        time.Time
	layout         HomeLayout
	accepted       bool
}

func (a *layoutApprovals) StageCall(ctx context.Context, in agents.StageRequest) (ids.ApprovalID, bool, error) {
	p, ok := principal.Actor(ctx)
	var layout HomeLayout
	if !ok || !a.evaluation.matches(ctx) || in.Tool != homeSaveTool || in.DiffHash == "" || datasource.StrictDecode(in.ProposedChange, &layout) != nil {
		return ids.ApprovalID{}, false, apperrors.ErrPermissionDenied
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	prior := a.proposal
	now := a.now()
	if prior.reader == p.UserID && prior.client == p.ConnectionID && prior.hash == in.DiffHash && now.Before(prior.expires) {
		return prior.id, prior.accepted, nil
	}
	a.proposal = layoutProposal{id: ids.New[ids.ApprovalKind](), reader: p.UserID, client: p.ConnectionID, hash: in.DiffHash, expires: now.Add(10 * time.Minute), layout: layout}
	return a.proposal.id, false, nil
}

func (a *layoutApprovals) ReleasableByCaller(context.Context, agents.StageRequest) bool { return false }

func (a *layoutApprovals) Redeem(ctx context.Context, id ids.ApprovalID, tool, hash string) (int64, bool, error) {
	actor, ok := principal.Actor(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.proposal
	if !ok || !a.evaluation.matches(ctx) || !p.accepted || id != p.id || tool != homeSaveTool || actor.UserID != p.reader || actor.ConnectionID != p.client || hash != p.hash || !a.now().Before(p.expires) {
		return 0, false, apperrors.ErrApprovalTokenInvalid
	}
	return p.layout.Revision, true, nil
}

// LayoutChange shows the exact layout the reader would replace.
type LayoutChange struct{ Before, After HomeLayout }

// PreviewChange checks the caller before revealing a pending change.
func (s *HomeSession) PreviewChange(ctx context.Context, id ids.ApprovalID) (LayoutChange, error) {
	a := s.changes
	a.mu.Lock()
	p := a.proposal
	a.mu.Unlock()
	reader, ok := principal.Actor(ctx)
	if !ok || reader.Type != principal.PrincipalHuman || reader.UserID != p.reader || id.IsZero() || p.id != id || !a.now().Before(p.expires) {
		return LayoutChange{}, apperrors.ErrNotFound
	}
	before, err := a.evaluation.layouts.Read(ctx)
	if err != nil {
		return LayoutChange{}, err
	}
	preview, err := a.evaluation.layouts.Preview(ctx, p.layout.Preset)
	if err != nil {
		return LayoutChange{}, err
	}
	if before.Revision != p.layout.Revision || !slices.Equal(preview.Panels, p.layout.Panels) {
		return LayoutChange{}, apperrors.ErrConflict
	}
	preview.Revision = before.Revision
	return LayoutChange{before, preview}, nil
}

// ConfirmChange consumes approval only for the layout the reader verified.
func (s *HomeSession) ConfirmChange(ctx context.Context, id ids.ApprovalID, after HomeLayout) error {
	preview, err := s.PreviewChange(ctx, id)
	if err != nil {
		return err
	}
	if !samePreset(preview.After, after) {
		return apperrors.ErrConflict
	}
	a := s.changes
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.proposal.id != id || a.proposal.accepted || !a.now().Before(a.proposal.expires) {
		return apperrors.ErrConflict
	}
	a.proposal.accepted = true
	return nil
}

func samePreset(want, got HomeLayout) bool {
	return want.Preset == got.Preset && want.Custom == got.Custom && want.Schema == got.Schema && want.PresetVersion == got.PresetVersion && want.Revision == got.Revision && slices.Equal(want.Panels, got.Panels)
}
