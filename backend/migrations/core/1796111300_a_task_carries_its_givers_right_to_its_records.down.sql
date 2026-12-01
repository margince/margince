-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '2s';

DROP TRIGGER IF EXISTS app_user_ends_work_right ON app_user;
DROP FUNCTION IF EXISTS app_user_ends_work_right();
DROP TRIGGER IF EXISTS activity_ends_work_right ON activity;
DROP FUNCTION IF EXISTS activity_ends_work_right();
DROP TRIGGER IF EXISTS activity_link_drops_work_right_on_retarget ON activity_link;
DROP FUNCTION IF EXISTS activity_link_drops_work_right_on_retarget();
ALTER TABLE activity_link DROP CONSTRAINT IF EXISTS activity_link_work_given_by_fkey;
ALTER TABLE activity_link DROP COLUMN IF EXISTS work_given_by;
