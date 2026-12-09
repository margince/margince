-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A fired message whose delivery the send checks parked can be discarded. It
-- ends cancelled and keeps its saved copy and delivery, so the queue still says
-- what stopped it. The check is looser than before, so every row passes it.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send DROP CONSTRAINT scheduled_send_released_shape;
ALTER TABLE scheduled_send ADD CONSTRAINT scheduled_send_released_shape CHECK (
    ((status = 'released' OR status = 'cancelled') AND (activity_id IS NOT NULL) AND (delivery_id IS NOT NULL))
    OR ((status <> 'released') AND (activity_id IS NULL) AND (delivery_id IS NULL))
) NOT VALID;
