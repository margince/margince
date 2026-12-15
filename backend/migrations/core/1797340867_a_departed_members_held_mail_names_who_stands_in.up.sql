-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- The colleague who stands in for a deactivated member's held business mail:
-- reads it and decides whether to share it, because the mailbox owner no
-- longer can. NULL for every member who has not been handed over. Identity
-- sets it with the handover of the member's work and clears it on
-- reactivation.
SET LOCAL lock_timeout = '3s';

ALTER TABLE app_user
    ADD COLUMN IF NOT EXISTS mail_standin_user_id uuid REFERENCES app_user(id) ON DELETE SET NULL;
