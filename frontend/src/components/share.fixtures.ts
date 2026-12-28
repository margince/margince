// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RecordGrant } from "./share.parts";

/** A colleague who may read one deal, with no end date. */
export const COLLEAGUE_GRANT: RecordGrant = {
  id: "g-1",
  record_type: "deal",
  record_id: "d-1",
  subject_type: "user",
  subject_id: "u-2",
  access: "read",
  granted_by: "u-1",
  reason: "Compliance review",
  expires_at: null,
  created_at: "2026-06-22T14:08:00Z",
  version: 1,
};
