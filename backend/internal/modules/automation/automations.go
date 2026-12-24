// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

// Automation instance CRUD (B-E15.4): per-workspace rows that
// parameterize the workflow engine's closed catalog. Every mutation is
// RBAC-gated on the `automation` config object and audited in its own
// transaction; the closed catalog (events.md §5) defines no
// automation.* event type, so these writes are ratified audit-only
// (waived with rationale in writeshape_test.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// AutomationStore owns the automation table (tableownership: this
// module) and the catalog lookups the transport needs.
type AutomationStore struct {
	// db binds the workspace this pass runs for (ADR-0091 §9 step 3).
	db      *database.DB
	now     func() time.Time
	catalog fieldcatalog.Reader
	// lists answers whether the lists a list rule names exist for its author.
	lists            Lists
	inquiries        InquiryRouting
	chats            ChatConversations
	stages           StageLookup
	quiet            QuietPopulationScan
	previewAuthority authz.Resolver
}

// NewAutomationStore binds the automation tables to the pool it is given.
func NewAutomationStore(db *database.DB) *AutomationStore {
	return &AutomationStore{db: db, now: time.Now}
}

// SetClock overrides the store's clock and returns the store. A Preview test
// pins it so "MatchesNow" and "WouldHaveFired" read seeded timestamps, never
// the wall clock.
func (s *AutomationStore) SetClock(now func() time.Time) *AutomationStore {
	s.now = now
	return s
}

// WithFieldCatalog supplies the current custom fields for setup and preview.
func (s *AutomationStore) WithFieldCatalog(catalog fieldcatalog.Reader) *AutomationStore {
	s.catalog = catalog
	return s
}

// WithLists wires the lists seam list rules are validated against.
func (s *AutomationStore) WithLists(lists Lists) *AutomationStore {
	s.lists = lists
	return s
}

// Automation is one configured instance.
type Automation struct {
	Configuration *configurationState
	ID            ids.AutomationID
	OwnerID       *ids.UserID
	Key           string
	Name          string
	Enabled       bool
	Params        json.RawMessage
	Version       int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	// PausedReason says why a rule paused itself; nil for a rule paused by
	// hand or running.
	PausedReason *string
	// SetterPassportID is the passport of the agent that created or enabled the
	// rule, until a user enables or edits it. Revoking that passport stops it.
	SetterPassportID *ids.UUID
	// Runs is how the rule has been running; only List reads it.
	Runs *RunSummary
}

// CreateAutomationInput instantiates a catalog key. Created PAUSED per
// the contract — enabling is a deliberate second PATCH.
type CreateAutomationInput struct {
	Key    string
	Name   string
	Params map[string]any
}

// UpdateAutomationInput carries the PATCH subset; nil means unchanged.
type UpdateAutomationInput struct {
	InitialRunConfirmed bool
	Name                *string
	Params              map[string]any
	Enabled             *bool
	OwnerID             *ids.UserID
	IfVersion           *int64
}

// AutomationPage is one keyset page, newest first.
type AutomationPage struct {
	Items      []Automation
	NextCursor string
	HasMore    bool
}

const automationColumns = `id, key, name, enabled, params, version, created_at, updated_at, paused_reason, owner_id, setter_passport_id`

// scanAutomation reads automationColumns, then any extra columns the
// statement selects after them.
func scanAutomation(row pgx.Row, extra ...any) (Automation, error) {
	var a Automation
	dest := append([]any{&a.ID, &a.Key, &a.Name, &a.Enabled, &a.Params, &a.Version, &a.CreatedAt, &a.UpdatedAt, &a.PausedReason, &a.OwnerID, &a.SetterPassportID}, extra...)
	err := row.Scan(dest...)
	return a, err
}

// List pages the workspace's live instances, each with its run summary.
func (s *AutomationStore) List(ctx context.Context, cursor *string, limit *int) (AutomationPage, error) {
	if err := auth.Require(ctx, "automation", principal.ActionRead); err != nil {
		return AutomationPage{}, err
	}
	n := storekit.ClampLimit(limit)
	args := []any{s.now().Add(-recentRunsWindow)}
	joins := storekit.SQLf(runSummaryJoins, len(args))
	where := "archived_at IS NULL"
	if cursor != nil && *cursor != "" {
		c, err := storekit.DecodeCursor("automations", *cursor)
		if err != nil {
			return AutomationPage{}, err
		}
		args = append(args, c.CreatedAt, c.ID)
		where += storekit.SQLf(" AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	var page AutomationPage
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The page is cut before the joins, so only its own rows read their runs.
		rows, err := tx.Query(ctx, storekit.SQLf(`
			SELECT %[1]s, %[2]s FROM (
				SELECT %[1]s FROM automation WHERE %[3]s ORDER BY created_at DESC, id DESC LIMIT %[4]d
			) a %[5]s
			ORDER BY created_at DESC, id DESC`,
			automationColumns, runSummaryColumns, where, n+1, joins), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var runs RunSummary
			a, err := scanAutomation(rows, &runs.LastRunAt, &runs.LastRunStatus, &runs.RecentRuns)
			if err != nil {
				return err
			}
			a.Runs = &runs
			page.Items = append(page.Items, a)
		}
		return rows.Err()
	})
	if err != nil {
		return AutomationPage{}, err
	}
	if err := s.readConfigurationStates(ctx, page.Items); err != nil {
		return AutomationPage{}, err
	}
	if len(page.Items) > n {
		page.Items = page.Items[:n]
		last := page.Items[len(page.Items)-1]
		next, err := storekit.EncodeCursor("automations", last.CreatedAt, last.ID.UUID)
		if err != nil {
			return AutomationPage{}, err
		}
		page.NextCursor = next
		page.HasMore = true
	}
	return page, nil
}

// Get reads one live instance; an archived or foreign row reads as
// absent.
func (s *AutomationStore) Get(ctx context.Context, id ids.AutomationID) (Automation, error) {
	if err := auth.Require(ctx, "automation", principal.ActionRead); err != nil {
		return Automation{}, err
	}
	var a Automation
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		a, err = scanAutomation(tx.QueryRow(ctx, storekit.SQLf(
			`SELECT %s FROM automation WHERE id = $1 AND archived_at IS NULL`, automationColumns,
		), id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		return err
	})
	if err != nil {
		return Automation{}, err
	}
	records := []Automation{a}
	if err := s.readConfigurationStates(ctx, records); err != nil {
		return Automation{}, err
	}
	return records[0], nil
}

// Create instantiates a catalog key, always paused. The catalog entry —
// not the request — supplies trigger, action, and tier snapshots.
func (s *AutomationStore) Create(ctx context.Context, in CreateAutomationInput) (Automation, error) {
	if err := auth.Require(ctx, "automation", principal.ActionCreate); err != nil {
		return Automation{}, err
	}
	entry, ok := CatalogEntryByKey(in.Key)
	if !ok {
		return Automation{}, &ParamError{Field: keyCatalogKey, Reason: "not a catalog automation type"}
	}
	if err := requireAuthorCeiling(ctx, entry); err != nil {
		return Automation{}, err
	}
	if in.Name == "" {
		return Automation{}, &ParamError{Field: keyName, Reason: "must not be empty"}
	}
	if entry.Trigger == eventListEvaluated {
		in.Params = maps.Clone(nonNilParams(in.Params))
		if _, set := in.Params[paramIncludeImportedChanges]; !set {
			in.Params[paramIncludeImportedChanges] = false
		}
	}
	if err := entry.Validate(in.Params); err != nil {
		return Automation{}, err
	}
	in.Params = canonicalChatAccount(in.Key, in.Params)
	if err := s.validateRefs(ctx, entry, in.Params); err != nil {
		return Automation{}, err
	}
	paramsJSON, err := json.Marshal(nonNilParams(in.Params))
	if err != nil {
		return Automation{}, err
	}
	triggerJSON, actionJSON, err := entrySnapshots(entry)
	if err != nil {
		return Automation{}, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		return Automation{}, apperrors.ErrPermissionDenied
	}

	var a Automation
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := claimChatAccountTx(ctx, tx, in.Key, in.Params); err != nil {
			return err
		}
		setter, err := agentSetterOf(ctx, tx)
		if err != nil {
			return err
		}
		// Not read back: the API answers from RuleTier, which new rows store too.
		a, err = scanAutomation(tx.QueryRow(ctx, storekit.SQLf(`
			INSERT INTO automation (key, name, trigger, action, params, owner_id, enabled, tier, setter_passport_id)
			VALUES ($1, $2, $3, $4, $5, $6, false, $7, $8)
			RETURNING %s`, automationColumns),
			in.Key, in.Name, triggerJSON, actionJSON, paramsJSON, storekit.UUIDOrNil(actor.UserID), RuleTier(entry.Action), storekit.UUIDOrNil(setter)))
		if err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "create", "automation", a.ID.UUID, nil, map[string]any{
			keyCatalogKey: a.Key, keyName: a.Name, keyParams: in.Params, keyStatus: "paused", keySetterPassport: storekit.UUIDOrNil(setter),
		})
		return err
	})
	if err != nil {
		return Automation{}, err
	}
	return a, nil
}

// updateRule re-parameterizes, renames, or flips enabled/paused, honoring
// If-Match version skew.
func (s *AutomationStore) updateRule(ctx context.Context, id ids.AutomationID, in UpdateAutomationInput) (Automation, error) {
	if err := auth.Require(ctx, "automation", principal.ActionUpdate); err != nil {
		return Automation{}, err
	}
	var a Automation
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := auth.RefuseArchived(ctx, tx, "automation", id.UUID); err != nil {
			return err
		}
		// The row lock makes the state read and the update below one
		// race-free unit.
		if _, err := storekit.LockRow(ctx, tx, "automation", id.UUID, storekit.LiveOnly); err != nil {
			return err
		}
		before, err := scanAutomation(tx.QueryRow(ctx, storekit.SQLf(
			`SELECT %s FROM automation WHERE id = $1 AND archived_at IS NULL`, automationColumns,
		), id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if in.IfVersion != nil && *in.IfVersion != before.Version {
			return apperrors.ErrVersionSkew
		}
		if nothingToWrite(ctx, before, in) {
			a = before
			return nil
		}
		if err := refuseAgentRuleChange(ctx, before, in); err != nil {
			return err
		}
		claimed, err := settleRuleOwner(ctx, tx, before, in)
		if err != nil {
			return err
		}
		if !claimed.IsZero() {
			if _, err := storekit.Audit(ctx, tx, "update", "automation", id.UUID,
				map[string]string{keyOwnerID: ""}, map[string]string{keyOwnerID: claimed.String()}); err != nil {
				return err
			}
		}
		paramsJSON, setter, err := s.checkedUpdate(ctx, tx, before, in)
		if err != nil {
			return err
		}
		a, err = scanAutomation(tx.QueryRow(ctx, storekit.SQLf(`
			UPDATE automation SET
			  name = coalesce(@name, name),
			  params = coalesce(@params, params),
			  enabled = coalesce(@enabled, enabled),
			  enabled_from = CASE WHEN (NOT enabled AND @enabled::boolean)
			    OR (enabled AND @params::jsonb IS NOT NULL AND params IS DISTINCT FROM @params::jsonb)
			    THEN @changed ELSE enabled_from END,
			  owner_id = coalesce(@owner, owner_id),
			  setter_passport_id = @setter,
			  paused_reason = CASE WHEN @enabled::boolean IS NULL THEN paused_reason END,
			  version = version + 1,
			  updated_at = @changed
			WHERE id = @id
			RETURNING %s`, automationColumns), pgx.NamedArgs{
			"id": id, "name": in.Name, keyParams: paramsJSON, "enabled": in.Enabled,
			"changed": s.now().UTC(), argOwner: in.OwnerID, "setter": setter,
		}))
		if err != nil {
			return err
		}
		beforeImage, afterImage := ruleUpdateImages(before, a, in)
		_, err = storekit.Audit(ctx, tx, "update", "automation", id.UUID, beforeImage, afterImage)
		return err
	})
	if err != nil {
		return Automation{}, err
	}
	return a, nil
}

// checkedUpdate revalidates the change and works out the params and setter
// the rule is written with.
func (s *AutomationStore) checkedUpdate(ctx context.Context, tx pgx.Tx, before Automation, in UpdateAutomationInput) ([]byte, *ids.UUID, error) {
	if err := s.revalidate(ctx, before, in); err != nil {
		return nil, nil, err
	}
	var paramsJSON []byte
	if in.Params != nil {
		var err error
		if paramsJSON, err = json.Marshal(canonicalChatAccount(before.Key, in.Params)); err != nil {
			return nil, nil, err
		}
	}
	setter, err := setterAfterUpdate(ctx, tx, before, in)
	return paramsJSON, setter, err
}

// archiveRule soft-deletes: the instance stops firing on the next event and
// vanishes from the surface, while its run records keep their referent.
// Audited as `archive` — the vocabulary has no `delete` verb.
func (s *AutomationStore) archiveRule(ctx context.Context, id ids.AutomationID) error {
	if err := auth.Require(ctx, "automation", principal.ActionDelete); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		before, err := scanAutomation(tx.QueryRow(ctx, storekit.SQLf(
			`SELECT %s FROM automation WHERE id = $1 FOR UPDATE`, automationColumns,
		), id))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		// Asked under the lock, so an overlapping archive reads this one's commit,
		// and a rule the caller cannot see stays not found.
		if archived, err := auth.ArchivedAlready(ctx, tx, "automation", id.UUID); err != nil || archived {
			return err
		}
		if err := refuseAgentArchivingSeeded(ctx, before); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE automation SET archived_at = $2, enabled = false WHERE id = $1 AND archived_at IS NULL`, id, s.now().UTC()); err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "archive", "automation", id.UUID,
			map[string]any{keyCatalogKey: before.Key, keyName: before.Name, auditEnabled: before.Enabled}, nil)
		return err
	})
}

// SeedStarterAutomationsTx enables the system-owned starters at bootstrap.
// A starter whose setup state is not "on" with empty params (missing required
// settings, or a draft that needs a contact's authority) stays paused.
func SeedStarterAutomationsTx(ctx context.Context, tx pgx.Tx) error {
	for _, entry := range Catalog() {
		if !entry.Seeded {
			continue
		}
		ready := seededEnabled(entry)
		paramsJSON, err := json.Marshal(nonNilParams(nil))
		if err != nil {
			return fmt.Errorf("seed automation %s: %w", entry.Key, err)
		}
		triggerJSON, actionJSON, err := entrySnapshots(entry)
		if err != nil {
			return err
		}
		// Not read back: the API answers from RuleTier, which new rows store too.
		if _, err := tx.Exec(ctx, `
			INSERT INTO automation (key, name, trigger, action, params, enabled, tier)
			VALUES (@key, @name, @trigger, @action, @params, @enabled, @tier)`,
			pgx.NamedArgs{
				keyCatalogKey: entry.Key, keyName: entry.Name, "trigger": triggerJSON,
				"action": actionJSON, keyParams: paramsJSON, "tier": RuleTier(entry.Action),
				auditEnabled: ready,
			}); err != nil {
			return fmt.Errorf("seed automation %s: %w", entry.Key, err)
		}
	}
	return nil
}

// seededEnabled is true when a starter with empty params is already "on" by
// the same setup check the Automations page uses.
func seededEnabled(entry CatalogEntry) bool {
	seeded := Automation{Key: entry.Key, Params: json.RawMessage(`{}`), Enabled: true}
	return configurationOf(seeded, false).State == commonapi.AutomationSetupStateOn
}

// entrySnapshots renders the catalog entry's trigger/action jsonb
// images stored on the instance row (§12.5 shape).
func entrySnapshots(entry CatalogEntry) ([]byte, []byte, error) {
	triggerJSON, err := json.Marshal(map[string]string{"event_type": entry.Trigger})
	if err != nil {
		return nil, nil, err
	}
	actionJSON, err := json.Marshal(map[string]string{fieldKind: entry.Action})
	if err != nil {
		return nil, nil, err
	}
	return triggerJSON, actionJSON, nil
}

func nonNilParams(params map[string]any) map[string]any {
	if params == nil {
		return map[string]any{}
	}
	return params
}
