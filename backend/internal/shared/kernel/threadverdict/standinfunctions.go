// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package threadverdict

import "fmt"

// StandInFunctionsSQL is the body of the migration that defines the function
// every visibility query asks about a stand-in. The predicate lives in the
// database, so each visibility query carries a call and no copy of it. A query
// that spelled the predicate out would be planned once per copy, and a
// connection keeps the planner's memory.
//
// standin_for answers which active colleague stands in for one departed member
// on one message, or null. It is plpgsql so the planner never inlines it back
// into the caller, and its search path is pinned.
//
// Held by: TestTheStandInFunctionsAreTheMigrationsText
// (backend/gates/standinfunctions_test.go)
func StandInFunctionsSQL() string {
	return fmt.Sprintf(`SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION standin_for(p_activity uuid, p_member uuid) RETURNS uuid
LANGUAGE plpgsql STABLE SET search_path = pg_catalog, public AS $body$
DECLARE
    found_standin uuid;
BEGIN
    SELECT departed.mail_standin_user_id INTO found_standin
      FROM activity a
      JOIN capture_import ci ON ci.activity_id = a.id AND ci.user_id = p_member
      JOIN app_user departed ON departed.id = ci.user_id AND departed.status = 'deactivated'
       AND departed.removed_at IS NULL
      JOIN app_user standin ON standin.id = departed.mail_standin_user_id
       AND standin.status = 'active' AND standin.removed_at IS NULL
     WHERE a.id = p_activity AND %s;
    RETURN found_standin;
END
$body$;
`, StandInMayOpenSQL("a", "ci"))
}
