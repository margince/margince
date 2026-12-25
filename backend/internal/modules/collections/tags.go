// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/auditentity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

type tagRow struct {
	ID          ids.TagID
	Name        string
	Color       *string
	Description *string
	// Suggestible lets the tag scout propose this tag from captured evidence.
	Suggestible bool
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ArchivedAt  *time.Time
	// MergedIntoID is the tag a merge folded this one into. It is nil on a tag
	// retired by hand, which is what tells the two apart.
	MergedIntoID   *ids.TagID
	MergedIntoName *string
}

// The survivor's name is read where the row is, so a rename of the kept tag
// shows on the merged one without a second write.
const tagColumns = `id, name, color, description, suggestible, version, created_at, updated_at, archived_at,
	merged_into_id, (SELECT kept.name FROM tag kept WHERE kept.id = tag.merged_into_id)`

func scanTag(r pgx.Row) (tagRow, error) {
	var t tagRow
	err := r.Scan(&t.ID, &t.Name, &t.Color, &t.Description, &t.Suggestible, &t.Version,
		&t.CreatedAt, &t.UpdatedAt, &t.ArchivedAt, &t.MergedIntoID, &t.MergedIntoName)
	return t, err
}

// Tags are workspace-shared vocabulary (no owner column): object RBAC
// gates them, row scope does not apply. The read is bounded by the same
// catalogCap as lists — see the constant for why the contract has no
// cursor here.
func (s *Store) ListTags(ctx context.Context, archived storekit.ArchivedFilter) ([]tagRow, bool, error) {
	if err := auth.Require(ctx, "tag", principal.ActionRead); err != nil {
		return nil, false, err
	}
	var out []tagRow
	truncated := false
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, truncated, err = listTagRows(ctx, tx, archived)
		return err
	})
	return out, truncated, err
}

func listTagRows(ctx context.Context, tx pgx.Tx, archived storekit.ArchivedFilter) ([]tagRow, bool, error) {
	sql := "SELECT " + tagColumns + " FROM tag"
	if archived != storekit.IncludeArchived {
		sql += " WHERE archived_at IS NULL"
	}
	rows, err := tx.Query(ctx, sql+" ORDER BY lower(name) LIMIT $1", catalogCap+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []tagRow
	for rows.Next() {
		t, err := scanTag(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(out) > catalogCap {
		return out[:catalogCap], true, nil
	}
	return out, false, nil
}

// CreateTag coins a word. Colour and description are both optional and both
// nullable, so a nil pointer is the column's own NULL rather than a default
// this store invented.
func (s *Store) CreateTag(ctx context.Context, name string, color, description *string) (tagRow, error) {
	if err := auth.Require(ctx, "tag", principal.ActionCreate); err != nil {
		return tagRow{}, err
	}
	name, err := ValidateTagName(name)
	if err != nil {
		return tagRow{}, err
	}
	if err := refuseUnknownColor(color); err != nil {
		return tagRow{}, err
	}
	var out tagRow
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = insertTagTx(ctx, tx, name, color, description)
		return err
	})
	if taken, ok := errors.AsType[*TagNameTakenError](err); ok {
		holder, live, findErr := s.FindTag(ctx, name)
		if findErr != nil {
			slog.WarnContext(ctx, "reading the tag that holds a name failed", "err", findErr)
		} else if live {
			taken.ExistingID = holder
		}
	}
	return out, err
}

// insertTagTx coins a validated name and audits it.
func insertTagTx(ctx context.Context, tx pgx.Tx, name string, color, description *string) (tagRow, error) {
	row := tx.QueryRow(ctx, `
		INSERT INTO tag (name, color, description)
		VALUES ($1, $2, $3)
		RETURNING `+tagColumns, name, color, description)
	out, err := scanTag(row)
	if err != nil {
		if constraint, ok := storekit.UniqueViolation(err); ok && constraint == uqTagName {
			return tagRow{}, &TagNameTakenError{}
		}
		return tagRow{}, err
	}
	_, err = storekit.Audit(ctx, tx, "create", auditentity.Tag, out.ID.UUID, nil, map[string]any{nameField: out.Name})
	return out, err
}

func (s *Store) ArchiveTag(ctx context.Context, id ids.TagID) (tagRow, error) {
	if err := requireVocabularyAuthority(ctx, principal.ActionDelete); err != nil {
		return tagRow{}, err
	}
	var out tagRow
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := storekit.LockRow(ctx, tx, "tag", id.UUID, storekit.IncludeArchived); err != nil {
			return err
		}
		archived, err := auth.ArchivedAlready(ctx, tx, "tag", id.UUID)
		if err != nil {
			return err
		}
		if archived {
			out, err = scanTag(tx.QueryRow(ctx, "SELECT "+tagColumns+" FROM tag WHERE id = $1", id))
			return err
		}
		row := tx.QueryRow(ctx,
			"UPDATE tag SET archived_at = now() WHERE id = $1 AND archived_at IS NULL RETURNING "+tagColumns, id)
		if out, err = scanTag(row); errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		} else if err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "archive", auditentity.Tag, id.UUID, nil, nil)
		return err
	})
	return out, err
}

type taggableRow struct {
	// ID is the taggable link-row id — a join row, not a first-class
	// entity, so it stays untyped.
	ID    ids.UUID
	TagID ids.TagID
	// EntityType + EntityID are the polymorphic tag target (any entity),
	// so the id stays untyped (rule 6).
	EntityType string
	EntityID   ids.UUID
	CreatedAt  time.Time
}

// assigningPrincipal names who is putting this tag on this record, for the
// taggable row's own columns. Both are nullable and both stay nil for a
// principal the auth layer never bound: an assignment whose author is unknown
// has to READ as unknown, because "system" would be a claim nobody made.
//
// The kind is the coarse one the record page shows — a reader needs to know a
// tag arrived from an import rather than from a colleague, and does not need
// the passport behind it. Connector and system principals are deliberately
// unmapped: neither applies tags today, and inventing a name for a caller
// that does not exist is how a wrong label gets believed later.
func assigningPrincipal(ctx context.Context) (*ids.UUID, *string) {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return nil, nil
	}
	var kind string
	switch actor.Type {
	case principal.PrincipalHuman:
		kind = "human"
	case principal.PrincipalAgent:
		kind = "agent"
	default:
		return nil, nil
	}
	// OnBehalfOf is the human authority behind an agent action; an agent
	// tagging a record is that human's reach, so the row names them and the
	// kind says the hand was an agent's.
	who := actor.UserID
	if actor.Type == principal.PrincipalAgent && actor.OnBehalfOf != (ids.UUID{}) {
		who = actor.OnBehalfOf
	}
	if who == (ids.UUID{}) {
		return nil, &kind
	}
	return &who, &kind
}

func (s *Store) ApplyTag(ctx context.Context, tagID ids.TagID, entityType string, entityID ids.UUID) (taggableRow, error) {
	return s.applyTag(ctx, tagID, entityType, entityID, false)
}

// ApplyTagKeepingRemoval is ApplyTag for an automated filing: it has the same
// authorization checks, but a tag a human removed from the record answers
// ErrConflict and stays removed.
func (s *Store) ApplyTagKeepingRemoval(ctx context.Context, tagID ids.TagID, entityType string, entityID ids.UUID) error {
	_, err := s.applyTag(ctx, tagID, entityType, entityID, true)
	return err
}

func (s *Store) applyTag(ctx context.Context, tagID ids.TagID, entityType string, entityID ids.UUID, keepRemoval bool) (taggableRow, error) {
	// Required by the contract, true only if checked: the zero UUID would reach
	// the row-scope link gate and answer not-found for a record nobody named.
	if err := httperr.RequireBodyID(entityIDField, entityID); err != nil {
		return taggableRow{}, err
	}
	// READ on the vocabulary, not update: `tag` authority now governs the
	// VOCABULARY — who may coin, rename or retire a word — and only Admin and
	// Ops hold it. Applying an existing word is not a change to the
	// vocabulary, so requiring tag.update here would have made every rep who
	// tags a company also able to invent tags.
	if err := auth.Require(ctx, "tag", principal.ActionRead); err != nil {
		return taggableRow{}, err
	}
	if !acceptsEntityType(entityType) {
		return taggableRow{}, &BadInputError{Field: entityTypeField, Reason: "must be " + memberEntityVocabulary}
	}
	// UPDATE on the target, not merely read. A tag steers filters and
	// automations, so a caller who may only read a record must not change it
	// with one. This is the object grant. The row gate is applyTagTx's
	// EnsureWritableLive: not-found for a record the caller cannot see, and
	// ErrArchived for an archived record the caller can see.
	if err := auth.Require(ctx, entityType, principal.ActionUpdate); err != nil {
		return taggableRow{}, err
	}
	var out taggableRow
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var applyErr error
		out, applyErr = applyTagWithRemovalPolicyTx(ctx, tx, tagID, entityType, entityID, nil, keepRemoval)
		return applyErr
	})
	return out, err
}

// ApplyTagTx is ApplyTag inside a caller-opened transaction.
//
// The importer needs it: a record it creates and the tag that files it must
// land together, or a crash between the two leaves a row in the estate that
// the batch it belongs to cannot find. Same gates in the same order — the
// caller runs them before opening its transaction, which is where the object
// grants belong.
func (s *Store) ApplyTagTx(ctx context.Context, tx pgx.Tx, tagID ids.TagID, entityType string, entityID ids.UUID) (taggableRow, error) {
	if err := httperr.RequireBodyID(entityIDField, entityID); err != nil {
		return taggableRow{}, err
	}
	if err := auth.Require(ctx, "tag", principal.ActionRead); err != nil {
		return taggableRow{}, err
	}
	if !acceptsEntityType(entityType) {
		return taggableRow{}, &BadInputError{Field: entityTypeField, Reason: "must be " + memberEntityVocabulary}
	}
	if err := auth.Require(ctx, entityType, principal.ActionUpdate); err != nil {
		return taggableRow{}, err
	}
	return applyTagTx(ctx, tx, tagID, entityType, entityID, nil)
}

// applyTagTx is the write itself, shared by both entry points above so a change
// to what an application records reaches the HTTP caller and the importer
// together.
//
// The gates are the callers' — each runs them before reaching here, because a
// transaction is the wrong place to discover a caller had no authority.
// evidence lands on the audit row: an accepted suggestion names itself there.
func applyTagTx(ctx context.Context, tx pgx.Tx, tagID ids.TagID, entityType string, entityID ids.UUID, evidence map[string]any) (taggableRow, error) {
	return applyTagWithRemovalPolicyTx(ctx, tx, tagID, entityType, entityID, evidence, false)
}

func applyTagWithRemovalPolicyTx(ctx context.Context, tx pgx.Tx, tagID ids.TagID, entityType string, entityID ids.UUID, evidence map[string]any, keepRemoval bool) (taggableRow, error) {
	var out taggableRow
	err := func() error {
		var archived *time.Time
		err := tx.QueryRow(ctx, `SELECT archived_at FROM tag WHERE id = $1`, tagID).Scan(&archived)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && archived != nil) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		// Tagging a record changes it, so a caller who may only read the row
		// must not re-file it. EnsureWritableLive keeps the existence-hiding
		// EnsureLinkTarget gave. A record the caller cannot see answers
		// not-found. An archived record the caller can see answers ErrArchived.
		if err := holdTagTarget(ctx, tx, entityType, entityID); err != nil {
			return err
		}
		if err := lockTagAssignmentTx(ctx, tx, tagID, entityType, entityID); err != nil {
			return err
		}
		if keepRemoval {
			var removed bool
			err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM audit_log a
 WHERE a.entity_type='tag' AND a.entity_id=@tag AND a.actor_type NOT IN ('system','connector')
 AND a.after->'removed'->>'entity_type'=@entity_type
 AND a.after->'removed'->>'entity_id'=@entity_id::text)`,
				pgx.NamedArgs{"tag": tagID, "entity_type": entityType, "entity_id": entityID}).Scan(&removed)
			if err != nil {
				return err
			}
			if removed {
				return apperrors.ErrConflict
			}
		}
		by, byKind := assigningPrincipal(ctx)
		row := tx.QueryRow(ctx, `
			INSERT INTO taggable (tag_id, entity_type, entity_id, assigned_by, assigned_by_kind)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (tag_id, entity_type, entity_id) DO NOTHING
			RETURNING id, tag_id, entity_type, entity_id, created_at`,
			tagID, entityType, entityID, by, byKind)
		err = row.Scan(&out.ID, &out.TagID, &out.EntityType, &out.EntityID, &out.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("already tagged: %w", apperrors.ErrConflict)
		}
		if err != nil {
			return err
		}
		_, err = auditTagLink(ctx, tx, tagID, tagApplied, linkImage{EntityType: entityType, EntityID: entityID}, evidence)
		return err
	}()
	return out, err
}

// holdTagTarget is the row gate of a write that adds a tagging, and it holds the
// record FOR SHARE until commit. A sender purge locks a contact, asks whether a
// colleague tagged it, then anonymises it. A tagging that held nothing could
// commit between that question and the scrub, and be erased with the record.
func holdTagTarget(ctx context.Context, tx pgx.Tx, entityType string, entityID ids.UUID) error {
	if err := auth.EnsureWritableLive(ctx, tx, entityType, entityID); err != nil {
		return err
	}
	return auth.EnsureLinkTarget(ctx, tx, entityType, entityID)
}

// The keys a tag audit row files a tagging under.
const (
	tagApplied = auditentity.TagApplied
	tagRemoved = auditentity.TagRemoved
)

func auditTagLink(ctx context.Context, tx pgx.Tx, tagID ids.TagID, change string, link linkImage, evidence map[string]any) (ids.UUID, error) {
	return storekit.AuditEventWithEvidence(ctx, tx, "update", auditentity.Tag, tagID.UUID, map[string]any{change: link}, evidence)
}

// EnsureTaggable refuses a record this caller may not tag. Apply-by-name asks it
// first, so it never mints a tag for a record the caller cannot reach.
//
// The gate is ApplyTag's own: update on the target's object type and
// EnsureWritableLive for the row. A weaker question would admit a caller the
// write then refuses.
func (s *Store) EnsureTaggable(ctx context.Context, entityType string, entityID ids.UUID) error {
	if !acceptsEntityType(entityType) {
		return &BadInputError{Field: entityTypeField, Reason: "must be " + memberEntityVocabulary}
	}
	if err := auth.Require(ctx, entityType, principal.ActionUpdate); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		return auth.EnsureWritableLive(ctx, tx, entityType, entityID)
	})
}

// maxTagNameRunes bounds a tag name. Counted in RUNES, not bytes: the limit is
// about what a human can read on a badge, and a byte cap would let an English
// name run half again as long as a German one.
const maxTagNameRunes = 64

// NormalizeTagName is the ONE spelling rule every write path shares: create,
// rename, and the name an agent resolves against. Trim the ends, collapse any
// run of inner whitespace to one space.
//
// It exists because a vocabulary that holds "Key Account" and "Key  Account"
// has stopped being one, and the two are indistinguishable to a reader. The
// uniqueness index folds case; nothing folded spacing, so the collision it is
// there to prevent could still be typed.
//
// Held by: TestNormalizeTagName (collections/tagname_test.go)
func NormalizeTagName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// ValidateTagName applies the rule and says why a name is refused. An empty
// name and an over-long one are the caller's to fix, so both name the field.
func ValidateTagName(name string) (string, error) {
	normalized := NormalizeTagName(name)
	if !values.HasVisibleText(normalized) {
		return "", &BadInputError{Field: nameField, Code: codeRequired, Reason: "a tag needs a name"}
	}
	if utf8.RuneCountInString(normalized) > maxTagNameRunes {
		return "", &BadInputError{
			Field:  "name",
			Reason: fmt.Sprintf("must be at most %d characters", maxTagNameRunes),
		}
	}
	return normalized, nil
}

func tagSummary(t tagRow) TagSummary {
	out := TagSummary{TagID: t.ID.UUID, Name: t.Name, Archived: t.ArchivedAt != nil}
	if t.Color != nil {
		out.Color = *t.Color
	}
	return out
}

// VocabularyQuery is GET /tags' own two widenings: retired words, and each
// word's count of the records the caller can see carrying it.
type VocabularyQuery struct {
	IncludeArchived bool
	WithCarriedBy   bool
}

// TagVocabulary lists the workspace's tags for a caller outside this module.
//
// It reports TRUNCATION, because the read is capped at catalogCap and the
// caller's whole reason for asking is to find out whether a word already
// exists. A capped list handed over as if it were the vocabulary answers "no
// such tag" for every word past the cap — the exact false negative that makes
// a caller coin a duplicate, which is what reading the vocabulary was meant to
// prevent.
func (s *Store) TagVocabulary(ctx context.Context, q VocabularyQuery) ([]TagSummary, bool, error) {
	filter := storekit.LiveOnly
	if q.IncludeArchived {
		filter = storekit.IncludeArchived
	}
	var (
		rows      []tagRow
		reach     map[ids.TagID]int
		truncated bool
		err       error
	)
	if q.WithCarriedBy {
		rows, reach, truncated, err = s.ListTagsCarried(ctx, filter)
	} else {
		rows, truncated, err = s.ListTags(ctx, filter)
	}
	if err != nil {
		return nil, false, err
	}
	out := make([]TagSummary, 0, len(rows))
	for _, r := range rows {
		summary := tagSummary(r)
		if reach != nil {
			carriedBy := reach[r.ID]
			summary.CarriedBy = &carriedBy
		}
		out = append(out, summary)
	}
	return out, truncated, nil
}

// NewTag creates one and answers it in the cross-module shape.
func (s *Store) NewTag(ctx context.Context, name, color string) (TagSummary, error) {
	var colorArg *string
	if color != "" {
		colorArg = &color
	}
	row, err := s.CreateTag(ctx, name, colorArg, nil)
	if err != nil {
		return TagSummary{}, err
	}
	return tagSummary(row), nil
}
