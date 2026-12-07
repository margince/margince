-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- The two values fold back into the ones that stood for them before, so a later
-- write that copies such a row (a company merge) passes the older check.
SET LOCAL lock_timeout = '3s';

UPDATE site_read SET status_code = 'internal' WHERE status_code = 'ai_not_configured';
UPDATE company_technical_state SET last_outcome = 'failed' WHERE last_outcome = 'not_configured';

ALTER TABLE site_read DROP CONSTRAINT site_read_outcome_shape;
ALTER TABLE site_read ADD CONSTRAINT site_read_outcome_shape CHECK (
    ((status = 'deferred') AND (status_code = 'budget_deferred') AND (status_detail IS NOT NULL) AND (next_attempt_at IS NOT NULL))
    OR ((status = 'failed') AND (status_code IS NOT NULL)
        AND (status_code IN ('bot_blocked', 'http_client_error', 'http_server_error', 'timeout', 'dns', 'tls', 'robots_disallowed', 'unreadable', 'internal', 'stale_reclaim'))
        AND (status_detail IS NOT NULL))
    OR ((status IN ('queued', 'running', 'done', 'partial', 'cancelled')) AND (status_code IS NULL) AND (status_detail IS NULL) AND (next_attempt_at IS NULL))
) NOT VALID;

ALTER TABLE company_technical_state DROP CONSTRAINT company_technical_state_outcome_check;
ALTER TABLE company_technical_state ADD CONSTRAINT company_technical_state_outcome_check
    CHECK ((last_outcome IS NULL) OR (last_outcome IN ('applied', 'empty', 'failed', 'refused'))) NOT VALID;
