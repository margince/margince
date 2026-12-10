-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- Put the check back as this migration found it: present and not validated.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send
    DROP CONSTRAINT scheduled_send_released_shape,
    ADD CONSTRAINT scheduled_send_released_shape CHECK (
        ((status = 'released' OR status = 'cancelled') AND (activity_id IS NOT NULL) AND (delivery_id IS NOT NULL))
        OR ((status <> 'released') AND (activity_id IS NULL) AND (delivery_id IS NULL))
    ) NOT VALID;
