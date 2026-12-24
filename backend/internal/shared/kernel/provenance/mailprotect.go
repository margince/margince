// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package provenance

// MailFiledSQL is the test that a colleague filed the email on a record, or
// confirmed one of its links. A sender or domain hide, and a standing rule,
// leave such mail alone. alias is a compile-time SQL alias of activity.
func MailFiledSQL(alias string) string {
	return HumanFiledSQL(alias+".id") + `
	    OR EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = ` + alias + `.id AND l.relevance_source = 'human')`
}

// MailBusinessSenderSQL is the test that a colleague marked the email's sender
// as business. alias is a compile-time SQL alias of activity.
func MailBusinessSenderSQL(alias string) string {
	return `EXISTS (SELECT 1 FROM capture_sender_override o
	    WHERE o.address = ` + alias + `.counterparty_email AND o.decision = 'business')`
}

// MailProtectedSQL is the test that a sender or domain hide, a standing rule
// and a thread merge leave an email alone.
func MailProtectedSQL(alias string) string {
	return `(` + MailFiledSQL(alias) + ` OR ` + MailBusinessSenderSQL(alias) + `)`
}

// MailKeepsThreadShownSQL is protected mail of one importer that is still
// visible. A hide by hand reaches all of its mail, so a thread it hid has none.
func MailKeepsThreadShownSQL(alias, importedSQL string) string {
	return alias + `.kind = 'email' AND ` + alias + `.archived_at IS NULL AND ` + alias + `.hidden_at IS NULL
	   AND ` + importedSQL + ` AND ` + MailProtectedSQL(alias)
}
