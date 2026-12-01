-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '3s';

-- The customer's web domain as its source states it, folded the way
-- company_domain stores one. The match suggestions compare the two.
ALTER TABLE finance_external_customer ADD COLUMN domain text;
