// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { GrantSpec } from "./mefixture";
import { jsonResponse } from "./story-utils";

/** A duty to tell a contact we hold their data, found in a mailbox's history. */
export const NOTICE_DUTY: components["schemas"]["WorklistItem"] = {
  id: "n1",
  source: "notice_case",
  category: "system",
  level: 2,
  consequence: "legal_deadline_missed",
  because: [{ kind: "legal_deadline" }],
  actions: ["open"],
  occurred_precision: "instant",
  kind: "art14",
  due_at: "2026-02-28T09:00:00Z",
  overdue: true,
  owner: { kind: "unassigned" },
  acquisition: {
    kind: "mailbox_history",
    occurred_at: null,
    captured_at: "2026-01-28T09:00:00Z",
    captured_by: "connector:gmail",
    captured_by_name: null,
  },
  subject: { type: "contact", id: "c1", label: "Ana Kessler" },
};

/** Who may discharge it: the contact's record and the privacy queue. */
export const NOTICE_DUTY_GRANTS = {
  contact: ["read", "update"],
  privacy_request: ["read", "update"],
} satisfies GrantSpec;

export const noticeDutyRoutes = {
  "GET /contacts/c1/360": () =>
    jsonResponse({
      contact: { id: "c1", title: "Head of Purchasing" },
      last_inbound_at: "2026-01-20T09:00:00Z",
      sections_omitted: [],
    }),
  "GET /privacy/notice-case-reviews/n1": () =>
    jsonResponse({
      id: "n1",
      contact_id: "c1",
      rule: "art14",
      due_at: NOTICE_DUTY.due_at,
      state: "open",
      owner_user_id: null,
      attempts: 0,
      created_at: "2026-01-28T09:00:00Z",
      acquisition: NOTICE_DUTY.acquisition,
    }),
};
