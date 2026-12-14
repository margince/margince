// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package openfiling holds the one definition of "the open deals a message is
// filed on". The readiness writer, the buyer-words reader and the standing
// recompute queue all build on it.
package openfiling

// OpenDealSQL is the test for an open deal on the given deal alias.
func OpenDealSQL(deal string) string {
	return deal + ".status = 'open' AND " + deal + ".archived_at IS NULL"
}

// DealsOfActivitySQL selects the ids of the open deals one activity is filed
// on. The argument is a SQL expression for the activity id.
func DealsOfActivitySQL(activity string) string {
	return `SELECT od.id FROM activity_link ol JOIN deal od ON od.id = ol.deal_id
		WHERE ol.activity_id = ` + activity + ` AND ` + OpenDealSQL("od")
}
