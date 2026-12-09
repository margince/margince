-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- Put the stricter check back, not validated: a message discarded meanwhile
-- keeps its links, and the check binds only rows written from now on.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send DROP CONSTRAINT scheduled_send_released_shape;
ALTER TABLE scheduled_send ADD CONSTRAINT scheduled_send_released_shape CHECK (
    ((status = 'released') AND (activity_id IS NOT NULL) AND (delivery_id IS NOT NULL))
    OR ((status <> 'released') AND (activity_id IS NULL) AND (delivery_id IS NULL))
) NOT VALID;
