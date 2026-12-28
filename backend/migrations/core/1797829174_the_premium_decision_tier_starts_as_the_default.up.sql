-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A stored binding with a decision model gets the same model on the new
-- Premium decision tier, once, so a task whose contract asks Premium keeps
-- asking the model the admin chose. An admin may change it there later. A
-- binding with no decision model keeps none: the decision round stays off.
SET LOCAL lock_timeout = '3s';

UPDATE setting
   SET value = value || jsonb_build_object('premium_decisions', value -> 'decisions'),
       updated_at = now()
 WHERE key = 'ai.routing'
   AND jsonb_typeof(value) = 'object'
   AND jsonb_typeof(value -> 'decisions') = 'object'
   AND coalesce(jsonb_typeof(value -> 'premium_decisions'), 'null') = 'null';
