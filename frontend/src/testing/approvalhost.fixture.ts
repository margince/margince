// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** A pending decision a record page opens from its own control. */
export const PENDING_CLOSE_DATE_APPROVAL = {
  id: "ap-1",
  kind: "close_date_correction",
  status: "pending",
  summary: "Confirm the real close date",
  proposed_by: "system:close-date",
  proposed_change: { deal_id: "d1", expected_close_date: "2026-11-15" },
  created_at: "2026-08-20T09:00:00Z",
  target_entity_type: "deal",
  target_entity_id: "d1",
};
