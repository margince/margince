// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type HeldThread = components["schemas"]["HeldThread"];
type HeldThreadList = components["schemas"]["HeldThreadListResponse"];

// The ledger asks a pending thread at most this often; one asked that often is
// stalled. The server's PendingMaxAttempts.
const stallAttempts = 2;

/**
 * One page of held threads holding `rows`, its counts taken from those rows, as
 * the server answers a list short enough for one page.
 */
export function heldThreadList(
  rows: readonly HeldThread[] = [],
  over: Partial<HeldThreadList> = {},
): HeldThreadList {
  const count = (status: string) =>
    rows.filter((row) => row.status === status).length;
  return {
    data: [...rows],
    page: { next_cursor: null, has_more: false },
    counts: {
      pending: count("pending"),
      unsure: count("unsure"),
      held: count("held"),
      held_by_owner: count("held_by_owner"),
      stalled: rows.filter(
        (row) => row.status === "pending" && row.attempts >= stallAttempts,
      ).length,
    },
    ...over,
  };
}

/**
 * The mail behind a held row, as the email-presentation read answers a reader
 * who was on the thread and may change who sees it.
 */
export function heldThreadPresentation(row: HeldThread) {
  const id = row.activity_id ?? "";
  return {
    id,
    lifecycle: "delivered",
    occurred_at: row.occurred_at ?? "2026-08-30T09:12:00Z",
    summary: {
      activity_id: id,
      occurred_at: row.occurred_at ?? "2026-08-30T09:12:00Z",
      version: 1,
      subject: row.subject,
      display_status: "participants",
      move: "none",
      attachment_count: 0,
    },
    body: "Hello Lena,\n\nthe revised terms are attached. Could you confirm the start date by Friday?\n\nBest, Marta",
    thread_key: row.thread_key,
    from: [{ address: "m.ortiz@steireif.de", name: "Marta Ortiz" }],
    to: [],
    cc: [],
    bcc: [],
    bcc_withheld: false,
    attachments: [],
    links: [],
    thread: { members: [], next_cursor: null },
    access: {
      content_state: "available",
      audience: "participants",
      selected_members: [],
      display_status: "participants",
      can_change: true,
      change_mode: "thread_contribution",
      held_by_others: false,
    },
    can_reply: false,
    can_forward: true,
    can_relink: false,
    version: 1,
  };
}
