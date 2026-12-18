// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Link lookups by an activity's, a contact's or a lead's key, fenced by OFFSET 0.
// Links that look empty to the planner then never get tested one by one.

import (
	"context"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// salesLinkSQL tests arms against the links of the activity under alias activity,
// as sales. OFFSET 0 keeps the activity filter ahead of the arms when links look empty.
func salesLinkSQL(activity, arms string) string {
	return `EXISTS (SELECT 1 FROM activity_link sales WHERE sales.activity_id = ` + activity + `.id AND ` + arms + ` OFFSET 0)`
}

// counterpartLinkSQL is true when the link under alias names a contact or a
// lead. A lead that is no contact yet is filed under its own key.
func counterpartLinkSQL(link string) string {
	return `(` + link + `.contact_id IS NOT NULL OR ` + link + `.lead_id IS NOT NULL)`
}

// counterpartLinksSQL is the activities filed under the contact or the lead of
// the link under alias link, named alias. OFFSET 0 keeps each lookup by its
// own key when the links look empty.
func counterpartLinksSQL(link, alias string) string {
	return `((SELECT contact_link.activity_id FROM activity_link contact_link WHERE contact_link.contact_id = ` + link + `.contact_id OFFSET 0)
	 UNION ALL (SELECT lead_link.activity_id FROM activity_link lead_link WHERE lead_link.lead_id = ` + link + `.lead_id OFFSET 0)) ` + alias
}

// readableLinksJoinSQL joins the activity under alias a to the links the reader
// may see, as wl, testing visibility only on that activity's own links.
func readableLinksJoinSQL(ctx context.Context, arg func(any) int) (string, error) {
	visible, err := auth.LinkTargetReadableClause(ctx, "wl", arg)
	if err != nil {
		return "", err
	}
	if visible == "" {
		visible = scopeUnbounded
	}
	return `LEFT JOIN LATERAL (SELECT wl.contact_id, wl.company_id, wl.deal_id FROM activity_link wl
	   WHERE wl.activity_id = a.id AND (` + visible + `) OFFSET 0) wl ON true`, nil
}
