// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type EmailPresentation = components["schemas"]["EmailPresentation"];

export const ACTIVITY = "01a05500-0000-7000-8000-0000000000a1";

/** One delivered mail as the server presents it; a test overrides what it reads. */
export function presentation(
  over: Partial<EmailPresentation> = {},
): EmailPresentation {
  return {
    id: ACTIVITY,
    lifecycle: "delivered",
    occurred_at: "2026-09-01T09:15:00Z",
    occurred_precision: "instant",
    summary: {
      activity_id: ACTIVITY,
      occurred_at: "2026-09-01T09:15:00Z",
      occurred_precision: "instant",
      version: 3,
      subject: "The signed contract",
      preview: "Attached, as agreed.",
      display_status: "team",
      move: "none",
      attachment_count: 2,
    },
    body: "Attached, as agreed.",
    thread_key: "t1",
    from: [{ address: "dana@acme.test", display_name: "Dana Buyer" }],
    to: [],
    cc: [],
    bcc: [],
    bcc_withheld: false,
    attachments: [
      {
        id: "01a05500-0000-7000-8000-0000000000f1",
        filename: "contract.pdf",
        byte_size: 248000,
        content_type: "application/pdf",
      },
      {
        id: "01a05500-0000-7000-8000-0000000000f2",
        filename: "annex.pdf",
        byte_size: null,
        content_type: "application/pdf",
      },
    ],
    links: [],
    thread: { members: [], next_cursor: null },
    access: {
      content_state: "available",
      audience: "workspace",
      selected_members: [],
      display_status: "team",
      can_change: false,
      change_mode: "message_audience",
    },
    can_reply: true,
    can_forward: true,
    can_relink: false,
    version: 3,
    ...over,
  };
}
