// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"io"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// WithBlobstore returns handlers whose attachment endpoints are backed by
// the given object store. Compose calls this for the roles that serve
// attachments; without it the attachment handlers answer 501.
func (h Handlers) WithBlobstore(blob blobstore.Store) Handlers {
	h.store = h.store.WithBlobstore(blob)
	return h
}

const attachmentColumns = `at.id, at.entity_type, at.entity_id, at.filename,
	at.content_type, at.byte_size, at.checksum, at.source, at.captured_by, at.created_at,
	at.category, at.title, at.doc_state, at.pinned, at.supersedes_id, ` + filedCompany + `,
	at.contract_id, at.bytes_withheld, at.url`

// filedCompany is the company a file belongs to, read from the record it is
// filed on. A company's file is its own, and a deal's file follows the deal's
// company as it is now. A contact's or a mail's file has none.
const filedCompany = `CASE at.entity_type
		WHEN 'company' THEN at.entity_id
		WHEN 'deal' THEN (SELECT filed.company_id FROM deal filed WHERE filed.id = at.entity_id) END`

// attachmentSource marks how the row was captured; a direct upload is "upload".
const attachmentSource = "upload"

// Audit payload keys for the attachment write shape.
const (
	fieldEntityType = "entity_type"
	fieldEntityID   = "entity_id"
	fieldCategory   = "category"
	fieldTitle      = "title"
	fieldStatus     = "status"
	fieldSource     = "source"
)

// ensureAttachmentParentVisible enforces that the caller can see the parent
// entity the attachment hangs off — an attachment has no independent
// authority, it inherits the parent's row scope. An activity parent scopes
// through the link-walk clause; the owner-scoped entities use the standard
// single-row visibility gate. Out of scope reads as ErrNotFound.
func ensureAttachmentParentVisible(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID) error {
	if entityType == "activity" {
		return auth.EnsureActivityContentVisible(ctx, tx, id)
	}
	return auth.EnsureVisibleExisting(ctx, tx, entityType, id)
}

// ensureAttachmentParentWritable gates every change to a file already on a
// record: the parent must be the caller's to change, not merely theirs to read.
// Out of scope still reads as ErrNotFound; a readable parent the caller may not
// change answers ErrPermissionDenied.
//
// It does not require a deal, contact or company parent to be LIVE, and
// that is the point of it being separate from the upload's gate below.
// Archiving a record must not strand the files on it: removing a misfiled
// document, relabelling one, and finishing a reading already in flight all run
// through here, and there is no unarchive verb to recover from refusing them.
// Freezing a removal because its parent was retired is the opposite of what
// retiring it meant.
//
// An ACTIVITY parent is the exception and always has been: EnsureActivityWritable
// reaches EnsureActivityContentVisibleLive, so an archived activity refuses here
// too. That asymmetry predates this split and is not part of it — an activity's
// content gate is a different rule from a record's lifecycle — but it is stated
// rather than left for a reader to discover, because the sentence above would
// otherwise read as a promise this function does not keep for every parent.
func ensureAttachmentParentWritable(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID) error {
	if entityType == "activity" {
		return auth.EnsureActivityWritable(ctx, tx, id)
	}
	return auth.EnsureWritable(ctx, tx, entityType, id)
}

// ensureAttachmentParentWritableLive is the UPLOAD's gate, and the only place
// the liveness applies: hanging a NEW file on a record adds to it, and an
// archived record takes nothing new. Every other write here removes or amends
// something already filed, which ensureAttachmentParentWritable admits.
//
// The activity arm needs no separate spelling — EnsureActivityWritable already
// reaches EnsureActivityContentVisibleLive, so that arm has always been live and
// the two gates differ only for a deal, contact or company parent.
func ensureAttachmentParentWritableLive(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID) error {
	if entityType == "activity" {
		return auth.EnsureActivityWritable(ctx, tx, id)
	}
	// HELD, not merely probed: the probe reads a snapshot and the attachment row
	// is a later statement of the same transaction. attachment is a table
	// Art. 17 erasure DELETEs and a filename routinely names the subject, so an
	// upload committing after the erasure restores a row whose destruction the
	// tombstone certifies — and the bytes reached the object store before the
	// transaction opened, so the erasure's own blob purge has already run past
	// them.
	//
	// The activity arm above is untouched: an activity is not an erasure subject,
	// and EnsureActivityWritable resolves liveness through the record it hangs
	// off rather than through a row this could lock.
	return auth.HoldWritableLive(ctx, tx, entityType, id)
}

// resolveAttachmentParent finds a live attachment's parent and requires the
// caller hold `action` on the parent's object type and authority over its row.
// GetAttachmentMeta needs this; ArchiveAttachment asks the archived-inclusive
// resolveArchivableAttachmentParent. A row-scope miss is
// ErrNotFound, and so is an object denial to a caller who cannot read the
// parent. One who can is refused a change with ErrPermissionDenied. A missing
// or archived row is ErrNotFound too, having no live parent to resolve.
// resolveHeldAttachmentParent is this for the chat capture flow, which also
// reaches the caller's own held screenshot.
// OpenAttachment does not call this. It reads storage_key in the same round
// trip, so the key it opens is from the snapshot the gates read.
//
// The row gate follows the ACTION rather than being visibility for everyone: a
// read needs only to see the parent, while archiving a file off a record
// changes that record and needs the parent to be the caller's to change. That
// distinction used to be invisible because every parent type a rep could see
// was also one they owned; with a project readable workspace-wide it is the
// difference between "look at another team's file" and "delete it".
func resolveAttachmentParent(ctx context.Context, tx pgx.Tx, id ids.UUID, action principal.Action) (string, error) {
	return resolveParentOf(ctx, tx, id, action, false)
}

func resolveHeldAttachmentParent(ctx context.Context, tx pgx.Tx, id ids.UUID, action principal.Action) (string, error) {
	return resolveParentOf(ctx, tx, id, action, true)
}

// resolveArchivableAttachmentParent is resolveAttachmentParent of an archived
// file too, so an archive finds a repeat. Another member's held screenshot
// stays hidden.
func resolveArchivableAttachmentParent(ctx context.Context, tx pgx.Tx, id ids.UUID, action principal.Action) (string, error) {
	return resolveParentWhere(ctx, tx, action, notHeldForOthersSQL, pgx.NamedArgs{"id": id, "holder": holderOf(ctx)})
}

// lockChangeableAttachment admits a change to a filed document and locks it.
// The parent gates run on an archived file too, so a caller who may change it
// learns it is archived (Archived) and one who may not is refused as for a live
// file. A held chat screenshot is no record's file yet and stays not found.
func lockChangeableAttachment(ctx context.Context, tx pgx.Tx, id ids.UUID) (string, storekit.RowLock, error) {
	entityType, err := resolveParentWhere(ctx, tx, principal.ActionUpdate,
		`NOT `+storekit.HeldAttachmentSQL("attachment"), pgx.NamedArgs{"id": id})
	if err != nil {
		return "", storekit.RowLock{}, err
	}
	lock, err := storekit.LockRow(ctx, tx, "attachment", id, storekit.IncludeArchived)
	if err != nil {
		return "", storekit.RowLock{}, err
	}
	return entityType, lock, auth.RefuseArchived(ctx, tx, "attachment", id)
}

func resolveParentOf(ctx context.Context, tx pgx.Tx, id ids.UUID, action principal.Action, held bool) (string, error) {
	reach, args := reachClause(ctx, id, held)
	return resolveParentWhere(ctx, tx, action, reach, args)
}

// resolveParentWhere runs the parent gates on the attachment row reach admits.
func resolveParentWhere(ctx context.Context, tx pgx.Tx, action principal.Action, reach string, args pgx.NamedArgs) (entityType string, err error) {
	var entityID ids.UUID
	row := tx.QueryRow(ctx, `SELECT entity_type, entity_id FROM attachment WHERE id = @id AND `+reach, args)
	switch scanErr := row.Scan(&entityType, &entityID); {
	case errors.Is(scanErr, pgx.ErrNoRows):
		return "", apperrors.ErrNotFound
	case scanErr != nil:
		return "", scanErr
	}
	if err := requireParentOrHide(ctx, entityType, action); err != nil {
		if action == principal.ActionRead || !errors.Is(err, apperrors.ErrNotFound) {
			return "", err
		}
		return "", deniedChange(ctx, tx, entityType, entityID)
	}
	// The visibility probe is WAIVED in backend/gates/writeauthority_test.go
	// under readAuthorityOnAWritePath:internal/modules/activities:ensureAttachmentParentVisible.
	// It admits only this read arm; a write reaches it only through deniedChange
	// above, after the write is refused, to choose 403 over 404. The waiver
	// excuses the FUNCTION, so read it before giving the probe any other write reach.
	if action == principal.ActionRead {
		if err := ensureAttachmentParentVisible(ctx, tx, entityType, entityID); err != nil {
			return "", err
		}
		return entityType, nil
	}
	if err := ensureAttachmentParentWritable(ctx, tx, entityType, entityID); err != nil {
		return "", err
	}
	return entityType, nil
}

// OpenAttachment resolves a live attachment (row-scoped through its parent)
// and opens its object for reading; the caller closes the reader. Archived
// or invisible attachments read as ErrNotFound.
func (s *Store) OpenAttachment(ctx context.Context, id ids.UUID) (crmcontracts.Attachment, io.ReadCloser, error) {
	return s.openReachable(ctx, id, false)
}

// OpenAttachmentToRead is OpenAttachment for a document reading, which also
// opens the caller's own held chat screenshot.
func (s *Store) OpenAttachmentToRead(ctx context.Context, id ids.UUID) (crmcontracts.Attachment, io.ReadCloser, error) {
	return s.openReachable(ctx, id, true)
}

func (s *Store) openReachable(ctx context.Context, id ids.UUID, held bool) (crmcontracts.Attachment, io.ReadCloser, error) {
	var (
		meta crmcontracts.Attachment
		key  string
	)
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var entityType, storageKey string
		var entityID ids.UUID
		var withheld bool
		reach, args := reachClause(ctx, id, held)
		row := tx.QueryRow(ctx, `SELECT entity_type, entity_id, storage_key, bytes_withheld
			   FROM attachment WHERE id = @id AND `+reach, args)
		switch err := row.Scan(&entityType, &entityID, &storageKey, &withheld); {
		case errors.Is(err, pgx.ErrNoRows):
			return apperrors.ErrNotFound
		case err != nil:
			return err
		}
		if err := requireParentOrHide(ctx, entityType, principal.ActionRead); err != nil {
			return err
		}
		if err := ensureAttachmentParentVisible(ctx, tx, entityType, entityID); err != nil {
			return err
		}
		// After the gates, so it tells an outsider nothing; cf. refuseWithheldBytes.
		if withheld {
			return ErrBytesWithheld
		}
		if s.blob == nil {
			return ErrBlobstoreUnconfigured
		}
		att, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		meta, key = att, storageKey
		return nil
	})
	if err != nil {
		return crmcontracts.Attachment{}, nil, err
	}
	rc, _, err := s.blob.Get(ctx, key)
	if err != nil {
		return crmcontracts.Attachment{}, nil, err
	}
	return meta, rc, nil
}

// GetAttachmentMeta resolves one attachment's metadata row, gated exactly
// like resolveAttachmentParent but without any object-store access:
// the extraction read and the request-access courtesy note both need only
// the row's identity. Archived or invisible reads as ErrNotFound.
func (s *Store) GetAttachmentMeta(ctx context.Context, id ids.UUID) (crmcontracts.Attachment, error) {
	var out crmcontracts.Attachment
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := resolveAttachmentParent(ctx, tx, id, principal.ActionRead); err != nil {
			return err
		}
		att, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		out = att
		return nil
	})
	return out, err
}

// ListAttachments returns the live attachments hung off one entity, newest
// first, keyset-paginated. The caller must be able to see the parent entity;
// otherwise the list is ErrNotFound (existence-hiding), never an empty page
// that would confirm the entity exists.
func (s *Store) ListAttachments(ctx context.Context, entityType string, entityID ids.UUID, cursor *string, limit *int) ([]crmcontracts.Attachment, storekit.Page, error) {
	if err := auth.Require(ctx, entityType, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	var out []crmcontracts.Attachment
	var page storekit.Page
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// The row scope makes each statement plan far longer than it runs.
		return database.ReuseGenericPlansTx(ctx, tx, func() (err error) {
			out, page, err = listAttachments(ctx, tx, entityType, entityID, cursor, limit)
			return err
		})
	})
	return out, page, err
}

// ListAttachmentsTx is ListAttachments inside a caller-opened transaction —
// the composite record read. Same gate, same parent check; only the
// transaction is borrowed.
func (s *Store) ListAttachmentsTx(ctx context.Context, tx pgx.Tx, entityType string, entityID ids.UUID, cursor *string, limit *int) ([]crmcontracts.Attachment, storekit.Page, error) {
	if err := auth.Require(ctx, entityType, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	return listAttachments(ctx, tx, entityType, entityID, cursor, limit)
}

func listAttachments(ctx context.Context, tx pgx.Tx, entityType string, entityID ids.UUID, cursor *string, limit *int) ([]crmcontracts.Attachment, storekit.Page, error) {
	if err := ensureAttachmentParentVisible(ctx, tx, entityType, entityID); err != nil {
		return nil, storekit.Page{}, err
	}
	lim := storekit.ClampLimit(limit)
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	var where string
	if entityType == holderContact || entityType == holderProject {
		// A contact's or project's Documents also holds the files of the
		// activities linked to it, each gated on its own activity.
		visible, err := visibleParentClause(ctx, arg)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		where = documentMembership(entityType, arg(entityID)) + " AND " + visible
	} else {
		where = sprintf(`at.entity_type = $%d AND at.entity_id = $%d AND at.archived_at IS NULL`,
			arg(entityType), arg(entityID))
	}
	if cursor != nil && *cursor != "" {
		c, err := storekit.DecodeCursor("attachments", *cursor)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		where += sprintf(` AND (at.created_at, at.id) < ($%d, $%d)`, arg(c.CreatedAt), arg(c.ID))
	}
	rows, err := tx.Query(ctx, `SELECT `+attachmentColumns+` FROM attachment at WHERE `+where+
		sprintf(` ORDER BY at.created_at DESC, at.id DESC LIMIT %d`, lim+1), args...)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	defer rows.Close()
	out := []crmcontracts.Attachment{}
	for rows.Next() {
		att, err := scanAttachment(rows)
		if err != nil {
			return nil, storekit.Page{}, err
		}
		out = append(out, att)
	}
	if err := rows.Err(); err != nil {
		return nil, storekit.Page{}, err
	}
	var page storekit.Page
	if len(out) > lim {
		out = out[:lim]
		last := out[len(out)-1]
		next, err := storekit.EncodeCursor("attachments", last.CreatedAt, ids.UUID(last.Id))
		if err != nil {
			return nil, storekit.Page{}, err
		}
		page = storekit.Page{HasMore: true, NextCursor: next}
	}
	if err := withMailOrigins(ctx, tx, out); err != nil {
		return nil, storekit.Page{}, err
	}
	return out, page, nil
}

// rowScanner is the shared Scan surface of pgx.Row and pgx.Rows.
type rowScanner interface{ Scan(dest ...any) error }

func readAttachment(ctx context.Context, tx pgx.Tx, id ids.UUID) (crmcontracts.Attachment, error) {
	return scanAttachment(tx.QueryRow(ctx, `SELECT `+attachmentColumns+` FROM attachment at WHERE at.id = $1`, id))
}

func scanAttachment(row rowScanner) (crmcontracts.Attachment, error) {
	var cols attachmentScan
	if err := row.Scan(cols.targets()...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return crmcontracts.Attachment{}, apperrors.ErrNotFound
		}
		return crmcontracts.Attachment{}, err
	}
	return cols.attachment(), nil
}

// attachmentScan holds the columns of attachmentColumns as Scan wants them,
// so a read that selects MORE than an attachment (the deal's Files area joins
// the file's origin) can scan one row into these targets plus its own.
type attachmentScan struct {
	att         crmcontracts.Attachment
	aid         ids.UUID
	entityType  string
	entityID    ids.UUID
	contentType *string
	byteSize    *int64
	checksum    *string
	capturedBy  string
	category    string
	docState    string
	supersedes  *ids.UUID
	companyID   *ids.UUID
	contractID  *ids.UUID

	bytesWithheld bool
	url           *string
}

// targets are the Scan destinations, in attachmentColumns order.
func (c *attachmentScan) targets() []any {
	return []any{
		&c.aid, &c.entityType, &c.entityID, &c.att.Filename,
		&c.contentType, &c.byteSize, &c.checksum, &c.att.Source, &c.capturedBy, &c.att.CreatedAt,
		&c.category, &c.att.Title, &c.docState, &c.att.Pinned, &c.supersedes, &c.companyID, &c.contractID,
		&c.bytesWithheld, &c.url,
	}
}

// attachment builds the wire shape from what was scanned.
func (c *attachmentScan) attachment() crmcontracts.Attachment {
	att := c.att
	att.Id = openapi_types.UUID(c.aid)
	att.EntityId = openapi_types.UUID(c.entityID)
	att.EntityType = crmcontracts.AttachmentEntityType(c.entityType)
	att.ContentType = c.contentType
	att.ByteSize = c.byteSize
	att.Checksum = c.checksum
	capturedBy := c.capturedBy
	att.CapturedBy = &capturedBy
	cat := crmcontracts.AttachmentCategory(c.category)
	att.Category = &cat
	state := crmcontracts.AttachmentDocState(c.docState)
	att.DocState = &state
	att.SupersedesId = uuidOrNil(c.supersedes)
	att.CompanyId = uuidOrNil(c.companyID)
	att.ContractId = uuidOrNil(c.contractID)
	withheld := c.bytesWithheld
	att.BytesWithheld = &withheld
	att.Url = c.url
	return att
}

// uuidOrNil maps an absent tenant-local pointer onto the wire's optional uuid
// without inventing a zero id for it.
func uuidOrNil(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	out := openapi_types.UUID(*id)
	return &out
}

// nullIfEmpty maps an absent content-type to a SQL NULL rather than an empty
// string, so the column reflects "unknown" honestly.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ensureContractFileable refuses a contract reference the uploader may not see.
//
// Naming a contract is a read of it, so an uploader who cannot see the
// agreement cannot file paper against it — otherwise the upload is an existence
// oracle, and the document lands under an agreement its owner never chose. A
// contract has no owner column, so its visibility is inherited from the deal it
// came from or its company; the contracts module owns that rule and this
// asks the same question by joining through it.
//
// Nil is the ordinary case: most client paper is about no particular agreement.
// An archived agreement takes no new paper; it answers Archived to a caller who
// passed the gates above.
func ensureContractFileable(ctx context.Context, tx pgx.Tx, contractID *ids.UUID) error {
	if contractID == nil {
		return nil
	}
	if err := auth.Require(ctx, "contract", principal.ActionRead); err != nil {
		return err
	}
	anchor, anchorID, err := auth.ContractAnchorTx(ctx, tx, *contractID)
	if err != nil {
		return err
	}
	if err := auth.EnsureAttachTarget(ctx, tx, anchor, anchorID); err != nil {
		return err
	}
	return auth.RefuseArchived(ctx, tx, contractTable, *contractID)
}
