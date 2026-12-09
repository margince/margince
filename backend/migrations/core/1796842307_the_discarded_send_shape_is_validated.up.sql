-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- Validate the check the migration before this one added NOT VALID, in a
-- transaction of its own so the scan holds only SHARE UPDATE EXCLUSIVE. It
-- cannot fail: the new check is looser than the one every row passed.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send VALIDATE CONSTRAINT scheduled_send_released_shape;
