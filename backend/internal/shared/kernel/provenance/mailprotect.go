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

// MailKeepsThreadShownSQL is visible protected mail of the importer that
// importerSQL names on ci. A mail first imported now is not protected by its sender.
func MailKeepsThreadShownSQL(alias, importerSQL string) string {
	return alias + `.kind = 'email' AND ` + alias + `.archived_at IS NULL AND ` + alias + `.hidden_at IS NULL
	   AND EXISTS (SELECT 1 FROM capture_import ci WHERE ci.activity_id = ` + alias + `.id AND ` + importerSQL + `
	                  AND (` + MailFiledSQL(alias) + ` OR (ci.imported_at <> now() AND ` + MailBusinessSenderSQL(alias) + `)))`
}

// MailHiddenByRuleSQL is the test that a standing hide rule hid the email and
// nobody has acted on it since. Such a hide is one seat's choice about its
// own mailbox, so it never spreads to a thread or to a second mailbox. A hide
// by hand names its hider. A copy of one carries its source's time, which
// is not the time of a rule audit row.
// alias is a compile-time SQL alias of activity.
func MailHiddenByRuleSQL(alias string) string {
	return `(` + alias + `.hidden_by IS NULL AND EXISTS (SELECT 1 FROM audit_log rh
	    WHERE rh.entity_type = 'activity' AND rh.entity_id = ` + alias + `.id AND rh.evidence->>'rule_id' IS NOT NULL
	      AND rh.occurred_at BETWEEN ` + alias + `.hidden_at - interval '5 seconds' AND ` + alias + `.hidden_at + interval '5 seconds'))`
}
