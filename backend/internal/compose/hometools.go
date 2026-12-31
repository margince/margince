// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

const (
	homeDealsTool     = "home_deals"
	homeChangesTool   = "home_changes"
	homeDiscoveryTool = "home_panels"
	homePreviewTool   = "home_preview_layout"
	homeSaveTool      = "home_save_layout"
	homeHealthTool    = "home_run_health"
)

type homeEvaluation struct {
	layouts  HomeLayouts
	deals    *deals.Store
	passport ids.UUID
}

type homeTool struct {
	evaluation homeEvaluation
	spec       mcp.ToolSpec
}

type homeWriter struct{ homeTool }

type homePageRequest struct {
	Since *time.Time `json:"since,omitempty"`
	After string     `json:"after,omitempty"`
}
type homeChange struct {
	Deal     string     `json:"deal"`
	Name     string     `json:"name"`
	Evidence []ids.UUID `json:"corrections"`
	Kinds    []string   `json:"kinds"`
	Changed  time.Time  `json:"changed"`
}
type homeChangePage struct {
	Total     int          `json:"total"`
	Deals     []homeChange `json:"deals"`
	Next      string       `json:"next,omitempty"`
	Truncated bool         `json:"truncated"`
}

type homePreset struct {
	Preset string `json:"preset" enum:"default,rep,manager"`
}
type homeHealthWindow struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}
type homeHealth struct {
	SharedUsage *ai.TraceCost      `json:"shared_usage,omitempty"`
	Declared    []string           `json:"declared"`
	Outcomes    []ProcessorOutcome `json:"outcomes"`
}

// NewHomeEvaluation is a separate catalog. No production transport or scheduled
// runner gains these verbs when an evaluator connects.
func (s *Server) NewHomeEvaluation(layouts HomeLayouts, store *deals.Store, passport ids.UUID) *HomeSession {
	e := homeEvaluation{layouts, store, passport}
	changes := &layoutApprovals{Approvals: approvalsAdapter{svc: NewApprovalsService(layouts.DB)}, evaluation: e, now: time.Now}
	opts := []agents.RegistryOption{agents.WithToolGate(e.matches), agents.WithGatedAccess(e.permits), agents.WithIdempotency(toolIdempotency(layouts.DB.Pool())), agents.WithReplayReader(NewProviderFor(layouts.DB))}
	gate := auth.NewGate(identityServiceFor(layouts.DB))
	if s.volumeMeter != nil {
		gate = auth.NewGate(identityServiceFor(layouts.DB), auth.WithVolumeMeter(s.volumeMeter))
		opts = append(opts, agents.WithVolumeCharger(s.volumeMeter), agents.WithCostShare(s.volumeMeter))
	}
	if s.trial != nil {
		opts = append(opts, agents.WithInstallationLock(s.trial.Lock))
	}
	registry := agents.NewRegistry(changes, gate, opts...)
	reads := []mcp.ToolSpec{
		agents.GatedSpec[struct{}, homeDealList](homeDealsTool, "Read my Deals panel", "Show deals in the current view, using its saved filters and order."),
		agents.GatedSpec[homePageRequest, homeChangePage](homeChangesTool, "List my changed deals", "List recent corrections on your own deals. Use since for overnight changes and next to continue. Restart on conflict."),
		agents.GatedSpec[struct{}, HomeChoices](homeDiscoveryTool, "List available Home panels", "Find panels and presets available to you."),
		agents.GatedSpec[homePreset, HomeLayout](homePreviewTool, "Preview my Home layout", "Inspect a preset and the revision it would replace."),
		agents.GatedSpec[homeHealthWindow, homeHealth](homeHealthTool, "Read processor health", "Count recorded processor outcomes over a window of up to 31 days."),
	}
	for _, spec := range reads {
		registry.Register(homeTool{e, spec})
	}
	save := homeSaveSpec()
	registry.Register(homeWriter{homeTool{e, save}})
	return &HomeSession{Registry: registry, changes: changes}
}

func (e homeEvaluation) matches(ctx context.Context) bool {
	p, ok := principal.Actor(ctx)
	return ok && p.Type == principal.PrincipalAgent && !p.UserID.IsZero() && p.UserID == p.OnBehalfOf && !e.passport.IsZero() && p.PassportID == e.passport
}

func (e homeEvaluation) permits(ctx context.Context, spec mcp.ToolSpec) bool {
	_, err := e.live(ctx, spec)
	return err == nil
}

func (e homeEvaluation) live(ctx context.Context, spec mcp.ToolSpec) (context.Context, error) {
	caller, ok := principal.Actor(ctx)
	if !ok || !e.matches(ctx) || !caller.Scopes.Has(spec.RequiredScope) || caller.Areas.Limited {
		return nil, apperrors.ErrPermissionDenied
	}
	a, err := identityServiceFor(e.layouts.DB).AuthenticateAgentByID(ctx, ids.From[ids.PassportKind](e.passport))
	if err != nil {
		return nil, apperrors.ErrPermissionDenied
	}
	p := a.Principal()
	if p.UserID != caller.UserID || p.ConnectionID != caller.ConnectionID || p.Areas.Limited || !p.Scopes.Has(spec.RequiredScope) {
		return nil, apperrors.ErrPermissionDenied
	}
	live := principal.WithActor(ctx, p)
	switch spec.Name {
	case homeChangesTool, homeDealsTool:
		err = auth.Require(live, "deal", principal.ActionRead)
	case homeHealthTool:
		err = auth.Require(live, "job_health", principal.ActionRead)
	case homeDiscoveryTool, homePreviewTool, homeSaveTool:
		err = auth.RequireHumanOrAgentScope(live, principal.ScopeRead)
	default:
		err = apperrors.ErrPermissionDenied
	}
	if err != nil {
		return nil, err
	}
	return live, nil
}

func (t homeTool) Spec() mcp.ToolSpec { return t.spec }

func (t homeTool) Handle(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	e := t.evaluation
	live, err := e.live(ctx, t.spec)
	if err != nil {
		return nil, err
	}
	switch t.spec.Name {
	case homeDealsTool:
		return e.dealView(live, raw)
	case homeChangesTool:
		var request homePageRequest
		if err := datasource.StrictDecode(raw, &request); err != nil {
			return nil, apperrors.ErrInvalidArgument
		}
		summary, err := e.deals.PendingChangesOwnedBy(live, request.Since)
		if err != nil {
			return nil, err
		}
		return changePage(summary, request.After)
	case homeHealthTool:
		var request homeHealthWindow
		if err := datasource.StrictDecode(raw, &request); err != nil {
			return nil, apperrors.ErrInvalidArgument
		}
		operations, err := (MailControls{DB: e.layouts.DB}).Operations(live, e.layouts.Extensions, request.From, request.Until)
		if err != nil {
			return nil, err
		}
		health := homeHealth{Outcomes: operations.Observed, SharedUsage: operations.SharedUsage}
		for _, component := range operations.Declared {
			health.Declared = append(health.Declared, component.ID)
		}
		return json.Marshal(health)
	case homeDiscoveryTool, homePreviewTool:
		return e.preview(live, t.spec.Name, raw)
	default:
		return nil, apperrors.ErrPermissionDenied
	}
}

func changePage(summary deals.ChangeSummary, after string) (json.RawMessage, error) {
	rows := make([]homeChange, 0, len(summary.Bundles))
	for _, b := range summary.Bundles {
		rows = append(rows, homeChange{Deal: b.DealID.String(), Name: b.DealName, Evidence: b.AuditLogIDs, Kinds: b.Kinds, Changed: b.LatestAt})
	}
	// A reordered list could silently omit a deal between pages.
	encoded, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	snapshot := sha256.Sum256(encoded)
	cursor := func(index int) string { return fmt.Sprintf("%x.%d", snapshot, index) }
	const limit = 25
	offset := 0
	if after != "" {
		offset = limit
		for offset < len(rows) && after != cursor(offset) {
			offset += limit
		}
		if offset >= len(rows) {
			return nil, apperrors.ErrConflict
		}
	}
	end := min(offset+limit, len(rows))
	page := homeChangePage{Total: summary.Deals, Truncated: summary.Truncated, Deals: rows[offset:end]}
	if end < len(rows) {
		page.Next = cursor(end)
	}
	return json.Marshal(page)
}

func (e homeEvaluation) preview(ctx context.Context, name string, raw json.RawMessage) (json.RawMessage, error) {
	p, ok := principal.Actor(ctx)
	if !ok {
		return nil, apperrors.ErrPermissionDenied
	}
	var result json.RawMessage
	err := e.layouts.DB.Tx(ctx, func(tx pgx.Tx) error {
		choices, err := e.readerChoices(ctx, tx, p.UserID)
		if err != nil {
			return err
		}
		if name == homeDiscoveryTool {
			if err := datasource.StrictDecode(raw, &struct{}{}); err != nil {
				return apperrors.ErrInvalidArgument
			}
			result, err = json.Marshal(choices)
			return err
		}
		var request homePreset
		if err := datasource.StrictDecode(raw, &request); err != nil || !slices.Contains(choices.Presets, request.Preset) {
			return apperrors.ErrInvalidArgument
		}
		prior, err := readGrid(ctx, tx, p.UserID, choices)
		if err != nil {
			return err
		}
		layout, err := choices.previewPreset(prior, request.Preset)
		if err != nil {
			return err
		}
		result, err = json.Marshal(layout)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (e homeEvaluation) readerChoices(ctx context.Context, tx pgx.Tx, user ids.UUID) (HomeChoices, error) {
	live, active, err := seatAuthorityTx(ctx, tx, user)
	if err != nil {
		return HomeChoices{}, err
	}
	if !active {
		return HomeChoices{}, apperrors.ErrPermissionDenied
	}
	return e.layouts.choices(live)
}

func (w homeWriter) WithApprovalTx(ctx context.Context, run func(context.Context) error) error {
	e := w.evaluation
	return e.layouts.DB.Tx(ctx, func(tx pgx.Tx) error {
		if err := identity.HoldAuthorizationTx(ctx, tx); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx, `SELECT revoked_at IS NULL AND expires_at>now() FROM passport WHERE id=@id FOR SHARE`, pgx.NamedArgs{"id": e.passport}).Scan(&active); err != nil {
			return err
		}
		if !active {
			return apperrors.ErrPermissionDenied
		}
		return run(database.WithHeldTx(ctx, tx))
	})
}

func (w homeWriter) StageInfo(ctx context.Context, raw json.RawMessage) (agents.StageInfo, error) {
	_, err := w.apply(ctx, raw, false)
	return agents.StageInfo{}, err
}

func (w homeWriter) Handle(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	if !agents.ApprovalRedeemed(ctx) {
		return nil, apperrors.ErrRequiresApproval
	}
	layout, err := w.apply(ctx, raw, true)
	if err != nil {
		return nil, err
	}
	return json.Marshal(layout)
}

func (w homeWriter) apply(ctx context.Context, raw json.RawMessage, save bool) (HomeLayout, error) {
	var layout HomeLayout
	if err := datasource.StrictDecode(raw, &layout); err != nil {
		return HomeLayout{}, apperrors.ErrInvalidArgument
	}
	e := w.evaluation
	err := e.layouts.DB.Tx(ctx, func(tx pgx.Tx) error {
		live, err := e.live(database.WithHeldTx(ctx, tx), w.spec)
		if err != nil {
			return err
		}
		p, ok := principal.Actor(live)
		if !ok {
			return apperrors.ErrPermissionDenied
		}
		choices, err := e.readerChoices(live, tx, p.UserID)
		if err != nil {
			return err
		}
		current, err := readGrid(live, tx, p.UserID, choices)
		if err != nil {
			return err
		}
		if current.Revision != layout.Revision {
			return apperrors.ErrConflict
		}
		want, err := choices.previewPreset(current, layout.Preset)
		if err != nil {
			return err
		}
		if !samePreset(want, layout) {
			return apperrors.ErrInvalidArgument
		}
		if save {
			return saveGrid(live, tx, p.UserID, choices, &layout, false)
		}
		return nil
	})
	if err != nil {
		return HomeLayout{}, err
	}
	return layout, nil
}

func homeSaveSpec() mcp.ToolSpec {
	save := agents.GatedSpec[HomeLayout, HomeLayout](homeSaveTool, "Save my Home layout", "Apply the exact preset returned by the preview to your own Home.")
	save.RequiredScope = principal.ScopeWrite
	save.Tier = mcp.TierConfirmationRequired
	save.WaitsEvenForItsUser = true
	return save
}
