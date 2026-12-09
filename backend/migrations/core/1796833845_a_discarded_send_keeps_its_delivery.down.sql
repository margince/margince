-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A discarded message loses its saved copy and delivery links, so the stricter
-- check holds again.
SET LOCAL lock_timeout = '3s';

UPDATE scheduled_send SET activity_id = NULL, delivery_id = NULL
 WHERE status = 'cancelled' AND delivery_id IS NOT NULL;
ALTER TABLE scheduled_send DROP CONSTRAINT scheduled_send_released_shape;
ALTER TABLE scheduled_send ADD CONSTRAINT scheduled_send_released_shape CHECK (
    ((status = 'released') AND (activity_id IS NOT NULL) AND (delivery_id IS NOT NULL))
    OR ((status <> 'released') AND (activity_id IS NULL) AND (delivery_id IS NULL))
) NOT VALID;
