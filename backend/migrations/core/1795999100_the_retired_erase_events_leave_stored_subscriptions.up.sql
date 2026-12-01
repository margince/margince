-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '3s';

-- company.erased and deal.erased left the public event contract. A stored
-- subscription that still names one would fail every save with a 422.
-- A subscription that names nothing else has no event left to wait for
-- (event_types may not be empty), so it is archived and paused.
UPDATE webhook_subscription
   SET archived_at = now(), state = 'paused', version = version + 1, updated_at = now()
 WHERE archived_at IS NULL
   AND event_types <@ ARRAY['company.erased', 'deal.erased']::text[];

UPDATE webhook_subscription
   SET event_types = array_remove(array_remove(event_types, 'company.erased'), 'deal.erased'),
       version = version + 1, updated_at = now()
 WHERE archived_at IS NULL
   AND event_types && ARRAY['company.erased', 'deal.erased']::text[];
