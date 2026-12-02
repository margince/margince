-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '2s';

-- The trigger that ends a member's stamps when they become an agent or a read
-- seat fires only on a later change. Stamps such members gave or held before it
-- existed end here, so a later full seat revives none.
UPDATE activity_link l SET work_given_by = NULL
  FROM activity a, app_user u
 WHERE a.id = l.activity_id AND u.id = a.assignee_id AND l.work_given_by IS NOT NULL
   AND (u.is_agent OR u.seat_type = 'read');

UPDATE activity_link l SET work_given_by = NULL
  FROM app_user u
 WHERE u.id = l.work_given_by
   AND (u.is_agent OR u.seat_type = 'read');
