// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import "testing"

// The verdict write changes four columns of the activity. The audit row names
// each of them, and the activity.updated event is staged by the same transaction.
func TestSettingAnOwedVerdictAuditsEveryChangedColumnAndAnnouncesTheUpdate(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	id := seedEmailRequest(t, e, "Audited verdict", "commitment", OwedVerdictAsksUs)
	var keys, auditXact, eventXact string
	var events int
	if err := e.owner.QueryRow(e.as(), `
		SELECT (SELECT string_agg(k, ',' ORDER BY k) FROM jsonb_object_keys(a.after) k),
		       a.xmin::text, coalesce(o.xmin::text, ''), (SELECT count(*) FROM event_outbox x WHERE x.envelope #>> '{trace,audit_log_id}' = a.id::text)
		  FROM audit_log a
		  LEFT JOIN event_outbox o ON o.envelope #>> '{trace,audit_log_id}' = a.id::text AND o.envelope->>'type' = 'activity.updated'
		 WHERE a.entity_type = 'activity' AND a.entity_id = $1 AND a.action = 'update' AND a.after ? 'owed_ask'
		 LIMIT 1`, id).Scan(&keys, &auditXact, &eventXact, &events); err != nil {
		t.Fatalf("reading the audit row of the verdict write: %v", err)
	}
	if keys != "owed_ask,owed_verdict,owed_verdict_at,owed_verdict_ruleset" {
		t.Errorf("the audit row names the columns %q, want all four the write changed", keys)
	}
	if events != 1 || eventXact != auditXact {
		t.Errorf("%d activity.updated events staged by transaction %q, want one in the audit row's transaction %q", events, eventXact, auditXact)
	}
}
