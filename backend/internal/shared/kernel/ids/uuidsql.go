// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ids

// ParsedUUIDSQL renders text cast to uuid when it is a canonical lowercase
// UUID, and NULL otherwise, so a malformed reference never fails the statement.
// text is trusted SQL, never a value from a request.
func ParsedUUIDSQL(text string) string {
	return "(CASE WHEN (" + text + ") ~ " +
		"'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' " +
		"THEN (" + text + ")::uuid END)"
}
