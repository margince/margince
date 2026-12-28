// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

// The designer's dry-run (A72/ADR-0035 Am.1): which records does this
// automation's When/If match RIGHT NOW, and how often would it have
// fired lately — WITHOUT applying anything. The match runs through the
// same canonical predicate engine the filter surfaces use
// (storekit.CompilePredicate, B-E15.10a), read-only end to end: a
// preview is a read, so it writes no domain, audit, or outbox row, but
// it IS gated like a read — the automation object gate plus the target
// table's own read gate and row scope.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	automationsapi "github.com/margince/margince/backend/internal/contracts/automations"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// The contract's window default and the sanity bound on it: the
// would-have-fired estimate is a designer aid over recent history, not a
// reporting query.
const (
	previewDefaultWindowDays = 30
	previewMaxWindowDays     = 90
	previewSampleLimit       = 5
)

// previewBaseWhereNotArchived is every previewDef's baseWhere below (and
// automations_preview_renewal.go's dynamic one) — one spelling for
// "exclude an archived row" rather than the literal repeated at each
// catalog entry.
const previewBaseWhereNotArchived = "t.archived_at IS NULL"

// AutomationPreviewInput carries the optional draft override: nil fields
// preview the stored instance as-is; a key/params pair previews an
// edited or not-yet-saved recipe (the editor's preview-before-save).
type AutomationPreviewInput struct {
	Key        *string
	Params     map[string]any
	WindowDays *int
}

// AutomationPreviewResult is the blast radius: visible matches, the
// honest count of matches the caller may NOT see (masked, never silently
// dropped), a small visible sample, and the trailing-window firing
// estimate (nil when the window count is not computable for the type).
type AutomationPreviewResult struct {
	Renewal                    *automationsapi.AutomationRenewalPreview
	Kind                       automationsapi.AutomationPreviewKind
	MatchesNowAvailable        bool
	HistoricalPreviewAvailable bool
	MatchesNow                 int
	ExcludedByPermission       int
	Sample                     []ids.UUID
	WindowDays                 int
	WouldHaveFired             *int
}

// previewDef is one catalog type's dry-run definition: the record table
// its When/If ranges over, the closed field vocabulary + predicate that
// IS the match, and the trailing-window firing count. unsupported marks
// a DOCUMENTED gap instead (see its own doc) — exactly one of
// (table+fields+match+firedCount) or unsupported is set.
type previewDef struct {
	dateWindow            *previewDateWindow
	historicalUnavailable bool
	readers               []principal.Principal
	eventOnly             bool
	table                 string
	baseWhere             string
	fields                map[string]storekit.Field
	match                 storekit.Predicate
	// firedCount counts trigger occurrences since the window start —
	// workspace-level (workspace-bounded), an estimate of event volume rather
	// than a per-row visibility question.
	firedCount func(ctx context.Context, tx pgx.Tx, since time.Time) (int, error)
	// unsupported names why this catalog key has no preview YET, when
	// non-empty: a documented, tested gap (see previewNotYetSupported's
	// doc), not a missing map entry — Preview answers a clean 422 naming
	// this reason instead of crashing or fabricating a wrong scope/match.
	unsupported string
}

// previewNotYetSupported builds a previewDef that documents a gap
// rather than fabricating one: previewDef's match is a STATIC
// storekit.Predicate over ONE table with ONE RBAC-scoped resource, and
// two catalog entries genuinely do not fit that shape yet —
// no_activity_reminder and check_in_cadence's candidate set spans every
// linked entity type (activities/lasttouch.go's LastTouchBefore
// coalesces contact/company/deal/lead) with no single RBAC resource
// to scope a row-visibility clause against, and BOTH their own "if" is
// relative to "now minus the instance's own N days" — a runtime value
// this registry's static map cannot parameterize on. Fabricating either
// risks a wrong or over-wide RBAC scope on a preview endpoint — a
// security-sensitive surface — which is worse than an honest "not yet".
// renewal_reminder is NOT here: its table and watched column are
// per-instance, so resolvePreviewRecipe builds its previewDef dynamically
// instead of listing it as a static gap — see that function's own doc.
func previewNotYetSupported(reason string) previewDef {
	return previewDef{unsupported: reason}
}

// Event previews describe future occurrences, never a count of stored records.
// Scheduled previews retain their population-specific readers.
func previewDefs() map[string]previewDef {
	defs := unsupportedPreviewDefs()
	for _, entry := range Catalog() {
		if !strings.HasPrefix(entry.Trigger, "clock:") {
			defs[entry.Key] = previewDef{eventOnly: true}
		}
	}
	return defs
}

// unsupportedPreviewDefs are the catalog entries previewNotYetSupported
// documents (its own doc explains why each cannot fit previewDef's
// static, single-table shape yet). renewal_reminder is NOT here: its
// previewDef is built dynamically per-instance instead (resolvePreviewRecipe).
func unsupportedPreviewDefs() map[string]previewDef {
	defs := map[string]previewDef{
		noActivityReminderName: previewNotYetSupported(
			"preview is not yet supported for no_activity_reminder: its candidate set spans every linked entity type with no single row-scoped resource to preview against",
		),
		checkInCadenceName: previewNotYetSupported(
			"preview is not yet supported for check_in_cadence: its candidate set spans every linked entity type with no single row-scoped resource to preview against",
		),
	}

	return defs
}

// Preview evaluates the automation's When/If against current workspace
// data without applying anything. The stored instance anchors RBAC and
// existence-hiding even for a draft override: previewing under a foreign
// id answers 404 exactly like Get.
func (s *AutomationStore) Preview(ctx context.Context, id ids.AutomationID, in AutomationPreviewInput) (AutomationPreviewResult, error) {
	stored, err := s.Get(ctx, id)
	if err != nil {
		return AutomationPreviewResult{}, err
	}
	readers, err := s.previewReaders(ctx, stored, in)
	if err != nil {
		return AutomationPreviewResult{}, err
	}
	if result, handled, err := s.quietPreview(ctx, stored, in, readers...); handled || err != nil {
		return result, err
	}
	now := s.now().UTC()
	def, window, err := resolvePreviewRecipe(ctx, s.catalog, stored, in, now)
	if err != nil {
		return AutomationPreviewResult{}, err
	}
	res := AutomationPreviewResult{WindowDays: window, Kind: automationsapi.AutomationPreviewKindPopulation, MatchesNowAvailable: true, HistoricalPreviewAvailable: true}
	if def.eventOnly {
		res.Kind = automationsapi.AutomationPreviewKindEvent
		res.MatchesNowAvailable = false
		res.HistoricalPreviewAvailable = false
		return res, nil
	}
	def.readers = readers
	// The dry-run reads the target records, so it carries their read
	// gate — the same admission a list over the same table demands.
	if err := auth.RequireReadForReaders(ctx, def.table, readers...); err != nil {
		return AutomationPreviewResult{}, err
	}

	since := now.AddDate(0, 0, -window)
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := def.measure(ctx, tx, since, &res); err != nil {
			return err
		}
		return def.renewalDetails(ctx, tx, &res)
	})
	if err != nil {
		return AutomationPreviewResult{}, err
	}
	return res, nil
}

// resolvePreviewRecipe picks the recipe under preview — the stored
// instance, or the request's draft override — and validates it exactly
// the way a save would, so the editor's preview 422s match its save 422s.
//
// renewal_reminder is the one key with no static previewDefs() entry:
// its table and watched column are per-instance (the workspace's own
// object/date_field params), so a static map entry cannot name them.
// renewalPreviewDef builds this instance's previewDef at request time
// instead, from whichever params are in effect (the draft override, or
// the stored instance's own) — see its own doc for what that recipe can
// and cannot answer. catalog (nil-safe, AutomationStore.WithFieldCatalog)
// is what lets that branch validate object+date_field against the
// workspace's own live custom-field catalog before ever building SQL
// around them — see renewalPreviewParams' own doc for why a save-time
// non-emptiness check is not enough here.
func resolvePreviewRecipe(ctx context.Context, catalog fieldcatalog.Reader, stored Automation, in AutomationPreviewInput, now time.Time) (previewDef, int, error) {
	key := stored.Key
	if in.Key != nil {
		key = *in.Key
	}
	entry, ok := CatalogEntryByKey(key)
	if !ok {
		return previewDef{}, 0, &ParamError{Field: keyCatalogKey, Reason: "not a catalog automation type"}
	}
	if in.Params != nil {
		if err := entry.Validate(in.Params); err != nil {
			return previewDef{}, 0, err
		}
	}
	window, err := previewWindow(in.WindowDays)
	if err != nil {
		return previewDef{}, 0, err
	}
	if key == renewalReminderName {
		p, err := renewalPreviewParams(ctx, catalog, stored, in)
		if err != nil {
			return previewDef{}, 0, err
		}
		return renewalPreviewDef(now, p), window, nil
	}
	def, ok := previewDefs()[key]
	if !ok {
		return previewDef{}, 0, fmt.Errorf("crmagents: catalog key %q has no preview definition", key)
	}
	if def.unsupported != "" {
		return previewDef{}, 0, &ParamError{Field: keyCatalogKey, Reason: def.unsupported}
	}
	return def, window, nil
}

func previewWindow(days *int) (int, error) {
	if days == nil {
		return previewDefaultWindowDays, nil
	}
	if *days < 1 || *days > previewMaxWindowDays {
		return 0, &ParamError{Field: "window_days", Reason: fmt.Sprintf("must be between 1 and %d days", previewMaxWindowDays)}
	}
	return *days, nil
}

func (def previewDef) scopeClause(ctx context.Context, alias string, arg func(any) int) (string, error) {
	return auth.ScopeClauseForReaders(ctx, def.table, alias, arg, def.readers...)
}

func (def previewDef) matchWhere() (string, []any, error) {
	var args []any
	if def.dateWindow != nil {
		w := def.dateWindow
		return def.baseWhere + " AND " + storekit.DateWindowSQL(w.column, w.from, w.to, w.recurring, registerArg(&args)), args, nil
	}
	match, err := storekit.CompilePredicate(def.match, def.fields, registerArg(&args))
	return def.baseWhere + " AND " + match, args, err
}

func (def previewDef) visibleWhere(ctx context.Context) (string, []any, error) {
	where, args, err := def.matchWhere()
	if err != nil {
		return "", nil, err
	}
	scope, err := def.scopeClause(ctx, "t", registerArg(&args))
	if err != nil {
		return "", nil, err
	}
	if scope != "" {
		where += " AND " + scope
	}
	return where, args, nil
}

func (def previewDef) countRows(ctx context.Context, tx pgx.Tx, where string, args []any) (int, error) {
	var count int
	err := tx.QueryRow(ctx, storekit.SQLf(`SELECT count(*) FROM %s t WHERE %s`, def.table, where), args...).Scan(&count)
	return count, err
}

func (def previewDef) measure(ctx context.Context, tx pgx.Tx, since time.Time, res *AutomationPreviewResult) error {
	totalWhere, totalArgs, err := def.matchWhere()
	if len(def.readers) > 0 {
		authorizer := def
		authorizer.readers = def.readers[1:]
		totalWhere, totalArgs, err = authorizer.visibleWhere(principal.WithActor(ctx, def.readers[0]))
	}
	if err != nil {
		return err
	}
	total, err := def.countRows(ctx, tx, totalWhere, totalArgs)
	if err != nil {
		return err
	}
	where, args, err := def.visibleWhere(ctx)
	if err != nil {
		return err
	}
	res.MatchesNow, err = def.countRows(ctx, tx, where, args)
	if err != nil {
		return err
	}
	res.ExcludedByPermission = total - res.MatchesNow
	rows, err := tx.Query(ctx, storekit.SQLf(`SELECT t.id FROM %s t WHERE %s ORDER BY t.id LIMIT %d`,
		def.table, where, previewSampleLimit), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return err
		}
		res.Sample = append(res.Sample, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(def.readers) > 0 || def.historicalUnavailable {
		res.HistoricalPreviewAvailable = false
		return nil
	}
	fired, err := def.firedCount(ctx, tx, since)
	if err != nil {
		return err
	}
	res.WouldHaveFired = &fired
	return nil
}

// registerArg is the CompilePredicate/ScopeClauseFor bind-registration
// convention over a caller-owned slice.
func registerArg(args *[]any) func(any) int {
	return func(v any) int {
		*args = append(*args, v)
		return len(*args)
	}
}
