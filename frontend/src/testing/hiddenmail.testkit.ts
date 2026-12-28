// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type Activity = components["schemas"]["Activity"];

/** One email as `GET /activities?include_hidden=true` answers it, hidden by default. */
export function mail(
  id: string,
  occurredAt: string,
  over: Partial<Activity> = {},
): Activity {
  const subject = over.subject ?? "Renewal terms";
  const direction = over.direction ?? "inbound";
  return {
    id,
    kind: "email",
    subject,
    occurred_at: occurredAt,
    occurred_precision: "instant",
    direction,
    thread_key: "t-renewal",
    is_done: false,
    offers_email: false,
    source: "gmail",
    captured_by: "connector:gmail:u1",
    created_at: occurredAt,
    updated_at: occurredAt,
    audience: "workspace",
    content_state: "available",
    version: 1,
    mail_hidden: true,
    email_summary: {
      activity_id: id,
      occurred_at: occurredAt,
      occurred_precision: "instant",
      version: 1,
      subject,
      preview: "The price stays as agreed until the end of next year.",
      counterparty: "Dana Buyer",
      direction,
      display_status: "workspace",
      move: "needs_reply",
      attachment_count: 0,
    },
    ...over,
  };
}

/** The same email once its thread is restored: the server leaves the field out. */
export function restored(hidden: Activity): Activity {
  const { mail_hidden: _, ...shown } = hidden;
  return shown;
}

export const hiddenThread: readonly [Activity, Activity] = [
  mail("m2", "2026-08-13T16:40:00Z", { subject: "Re: Renewal terms" }),
  mail("m1", "2026-08-12T08:55:00Z", { direction: "outbound" }),
];

/** Neighbouring newsletters, each its own thread, newest first. */
export const hiddenNewsletters: readonly Activity[] = [
  "October issue",
  "Webinar next week",
  "September issue",
].map((subject, at) =>
  mail(`n${3 - at}`, `2026-08-${12 - at}T08:00:00Z`, {
    subject,
    thread_key: `t-news-${3 - at}`,
    bulk_mail_attested: true,
  }),
);
