// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
)

// Links and internal attendees decide who finds and reads a meeting. A fold
// that gives one side a link or attendee it lacks would show its notes,
// documents and transcript to new readers. Such a pair stays apart.
// Both fragments take the side that may gain (%[1]s) and the other (%[2]s).
const (
	readerExtraSQL = `(EXISTS (SELECT 1 FROM activity_link x WHERE x.activity_id = %[1]s.id AND NOT EXISTS (
		          SELECT 1 FROM activity_link y WHERE y.activity_id = %[2]s.id
		             AND (y.entity_type, y.contact_id, y.company_id, y.deal_id, y.lead_id, y.project_id)
		                 IS NOT DISTINCT FROM (x.entity_type, x.contact_id, x.company_id, x.deal_id, x.lead_id, x.project_id)))
		 OR EXISTS (SELECT 1 FROM activity_participant x WHERE x.activity_id = %[1]s.id AND x.user_id IS NOT NULL AND NOT EXISTS (
		          SELECT 1 FROM activity_participant y WHERE y.activity_id = %[2]s.id AND y.user_id = x.user_id)))`
	contentHeldSQL = `((%[1]s) IS NOT NULL
		 OR EXISTS (SELECT 1 FROM attachment a WHERE a.owner_activity_id = %[2]s.id)
		 OR EXISTS (SELECT 1 FROM activity t WHERE t.source_activity_id = %[2]s.id AND t.source_system = '` + meetingoutcome.TranscriptSourceSystem + `'))`
)

// readersWidenedBy is the SQL condition that the copy's readers differ from the
// survivor's in a way that exposes content. It checks both directions when both
// is true, and reads the aliases d (copy) and s (survivor).
func readersWidenedBy(both bool) string {
	forward := `(` + sprintf(readerExtraSQL, "d", "s") + ` AND ` + sprintf(contentHeldSQL, meetingoutcome.RecordBodySQL("s"), "s") + `)`
	if !both {
		return forward
	}
	return forward + ` OR (` + sprintf(readerExtraSQL, "s", "d") + ` AND ` + sprintf(contentHeldSQL, meetingoutcome.RecordBodySQL("d"), "d") + `)`
}

// MeetingCopyWidensReadersTx answers whether a fold would widen readership. It
// does when the survivor holds notes, documents or a transcript, and the copy
// has attendees or records the survivor lacks.
func MeetingCopyWidensReadersTx(ctx context.Context, tx pgx.Tx, duplicate, survivor ids.ActivityID) (bool, error) {
	var widens bool
	err := tx.QueryRow(ctx, `SELECT `+readersWidenedBy(false)+` FROM activity d, activity s
		WHERE d.id = $1 AND s.id = $2 AND d.restricted_at IS NULL AND s.restricted_at IS NULL`, duplicate, survivor).Scan(&widens)
	if err != nil {
		return false, fmt.Errorf("activities: comparing who may read a meeting and its copy: %w", err)
	}
	return widens, nil
}
