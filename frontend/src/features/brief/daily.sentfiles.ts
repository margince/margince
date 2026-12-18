// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { attachmentCount } from "../../design-system/emailentry";
import { activityDay } from "../../format/activitywhen";
import { formatDayMonth } from "../../format/format.dates";
import type { Locale } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";

import { activeDecisions } from "./home.queue";

// A sent file is work the reader completed. It says nothing about a buyer's response.
export function sentFiles(
  data: HomeDeals | undefined,
  locale: Locale,
  zone: string,
) {
  if (!data) return [];
  const active = new Set(activeDecisions(data.review).map((d) => d.obligation));
  const now = Date.parse(data.as_of);
  const sent = new Map<
    string,
    { age: number; date: string; subject: string; recipient: string }
  >();
  for (const item of data.other_work ?? []) {
    const mail = item.email_summary;
    if (
      item.source !== "awaiting_reply" ||
      item.subject?.type !== "deal" ||
      active.has(`sent:${item.id}`) ||
      active.has(`deal:${item.subject.id}`) ||
      mail?.direction !== "outbound" ||
      mail.activity_id !== item.id ||
      !item.actions.includes("open") ||
      !item.because?.some((reason) => reason.kind === "you_wrote_last") ||
      attachmentCount(mail) < 1 ||
      !mail.subject?.trim() ||
      !mail.occurred_at
    )
      continue;
    const age = now - Date.parse(mail.occurred_at);
    if (age >= 0 && age < 14 * 86400000) {
      sent.set(item.id, {
        age,
        date: activityDay(
          mail.occurred_at,
          mail.occurred_precision,
          locale,
          zone,
          formatDayMonth,
        ),
        subject: mail.subject,
        recipient: mail.counterparty ?? "",
      });
    }
  }
  return [...sent].sort(([, a], [, b]) => a.age - b.age);
}
