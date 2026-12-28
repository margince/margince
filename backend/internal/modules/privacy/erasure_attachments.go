// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

// The attachment half of Art. 17 erasure: the subject's uploaded BYTES, not
// only the rows that name them. It lives beside erasure.go rather than inside
// it so the cascade file stays under the file-length cap; erasureCascadeFiles
// in the PII-coverage gate lists both, so extracting this scrub here does not
// take the attachment table out of that gate's sight.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const entityTypeAttachment = "attachment"

// subjectAttachmentsWhere selects the attachments Art. 17 erasure removes for
// a contact: those hung off the contact and those on the contact's destroyable
// subject-only activities (floor-shielded correspondence keeps its
// attachments too). $1 is the contact id; $2/$3 are the statutory floor policy
// (FloorPolicy.sqlArgs).
var subjectAttachmentsWhere = `(entity_type = 'contact' AND entity_id = $1)
	   OR (entity_type = 'activity' AND entity_id IN (` + subjectOnlyDestroyable + `))`

// leadTwinAttachmentsWhere selects the files hung off the subject's lead twins,
// which the twins' anonymize keeps as rows. $1 is the wiped lead ids.
const leadTwinAttachmentsWhere = `entity_type = 'lead' AND entity_id = ANY($1::uuid[])`

// eraseSubjectAttachments removes the subject's own files, then those on the
// lead twins its erasure anonymized.
func eraseSubjectAttachments(ctx context.Context, tx pgx.Tx, blob blobstore.Store, reason string, subject ids.ContactID, leads []ids.UUID, floor FloorPolicy) error {
	floorCurrent, floorCarried := floor.sqlArgs()
	if err := eraseAttachments(ctx, tx, blob, reason, causeContactErasure, subjectAttachmentsWhere, subject, floorCurrent, floorCarried); err != nil {
		return err
	}
	return eraseAttachments(ctx, tx, blob, reason, causeContactErasure, leadTwinAttachmentsWhere, leads)
}

// eraseAttachments removes matching files; their delete trigger queues the bytes for
// the stored-object reap, then deletes their rows, in the caller's transaction.
// The queue entry commits or rolls back with the row delete. So a failed
// erasure leaves every object where its row still points.
//
// No object store refuses the erasure. Only a role with a store runs the reap,
// so nothing would delete the bytes the erasure certifies as gone.
func eraseAttachments(ctx context.Context, tx pgx.Tx, blob blobstore.Store, reason, cause, where string, args ...any) error {
	keys, err := soleHeldObjects(ctx, tx, where, args...)
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		if blob == nil {
			return fmt.Errorf("privacy: %d attachment object(s) to purge but no object store is configured", len(keys))
		}
		destroyedOutside(tx, armAttachmentObject)
	}
	// Keep the deleted IDs so their retained audit and event copies go too.
	scrubbed, err := scrubbedIDs(ctx, tx, `DELETE FROM attachment WHERE `+where+` RETURNING id`, args...)
	if err != nil {
		return err
	}
	return tombstoneCollateralScrubs(ctx, tx, entityTypeAttachment, scrubbed, reason, cause)
}

// soleHeldObjects locks the matched rows and answers the objects only they
// name. Identical files share one object, and an object another row still
// names stays. A withheld file's row has no object.
//
// Two statements, because a statement waiting on a row lock keeps its own
// snapshot. A capture holding a source row `FOR SHARE` may commit a new row
// naming the object meanwhile, and only the second statement sees it.
func soleHeldObjects(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]string, error) {
	locked, err := tx.Query(ctx, `SELECT id FROM attachment WHERE `+where+` FOR UPDATE`, args...)
	if err != nil {
		return nil, err
	}
	erased, err := pgx.CollectRows(locked, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("privacy: locking the attachments to erase: %w", err)
	}
	if len(erased) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT e.storage_key FROM attachment e
		 WHERE e.id = ANY($1::uuid[]) AND NOT e.bytes_withheld AND e.storage_key <> ''
		   AND NOT EXISTS (SELECT 1 FROM attachment o
		                    WHERE o.storage_key = e.storage_key AND o.id <> ALL($1::uuid[]))`, erased)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("privacy: reading the attachment objects to purge: %w", err)
	}
	return keys, nil
}

// scrubbedIDs runs a statement that returns the ids it scrubbed.
func scrubbedIDs(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var scrubbed []ids.UUID
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		scrubbed = append(scrubbed, id)
	}
	return scrubbed, rows.Err()
}
