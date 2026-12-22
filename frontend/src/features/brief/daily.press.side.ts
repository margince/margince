// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { bundleKinds } from "../../components/marginchanges";
import { formatMoney, formatMoneyWhole } from "../../format/format";
import type { Receipt } from "../../lib/handled";
import type { HomeDeals } from "../../lib/homedeals";
import type { HomeDone, HomeDoneDeal } from "../../lib/homedone";
import {
  changeReason,
  changeWhat,
  changeWhen,
} from "./brief.doneforyou.change";
import {
  nothingOverdue,
  paymentsCaveat,
  proven,
  syncedLine,
} from "./brief.payments";
import { milestoneWords } from "./daily.milestone";
import {
  count,
  joined,
  lines,
  type PressGroup,
  type PressReads,
  type PressSection,
  type PressStory,
  type PressWords,
} from "./daily.press.words";
import { recentWork } from "./daily.win";

// The blocks beside the deals on Home: done for you, the look back, payments.

function changeStory(
  receipt: Receipt,
  asOf: string,
  words: PressWords,
): PressStory {
  const { t, locale, zone } = words;
  const undone = receipt.review?.reversed || receipt.undo?.reversed;
  return {
    title: changeWhat(receipt, t, locale, zone),
    aside: changeWhen(receipt.occurred_at, asOf, locale, zone),
    meta: undone ? t("brief.changes.undone") : undefined,
    text: changeReason(receipt, t, locale) ?? undefined,
    quote:
      receipt.customer_quote &&
      `${t("brief.done.customerWrote")} ${receipt.customer_quote}`,
  };
}

function dealChanges(
  deal: HomeDoneDeal,
  data: HomeDone,
  words: PressWords,
): PressGroup {
  const { t, plural, locale } = words;
  const stories = deal.receipts.map((r) => changeStory(r, data.as_of, words));
  if (deal.unloaded > 0)
    stories.push({
      title: plural("brief.done.changeCount", deal.unloaded, {
        count: count(deal.unloaded, words),
      }),
      meta: deal.receipts.length ? undefined : bundleKinds(deal.kinds, t),
    });
  return {
    title: joined(
      deal.deal_name,
      deal.value_base_minor !== undefined &&
        formatMoneyWhole(deal.value_base_minor, data.base_currency, locale),
    ),
    stories,
  };
}

/** Every change Margince made, under the deal it changed. */
export function doneSection(
  done: NonNullable<PressReads["done"]>,
  words: PressWords,
): PressSection {
  const { t, plural } = words;
  const { data, stale } = done;
  const others = new Map<string, Receipt[]>();
  for (const receipt of data?.other_deal_changes ?? []) {
    const key = receipt.subject?.id ?? receipt.id;
    others.set(key, [...(others.get(key) ?? []), receipt]);
  }
  return {
    key: "done",
    title: t("brief.done.title"),
    groups: data
      ? [
          ...data.deals.map((deal) => dealChanges(deal, data, words)),
          ...[...others.values()].map((receipts) => ({
            title:
              receipts[0]?.subject?.label || t("worklist.handled.hiddenRecord"),
            stories: receipts.map((r) => changeStory(r, data.as_of, words)),
          })),
        ]
      : [],
    foot: lines(
      !data && t("daily.press.unread"),
      stale && t("state.stale"),
      !!data?.sources_unavailable.length && t("state.partial"),
      data?.truncated &&
        plural("brief.done.drawerSome", data.deals.length, {
          count: count(data.deals.length, words),
          total: count(data.deals_total, words),
        }),
    ),
  };
}

/** The newest milestones, or the files the reader sent when there are none. */
export function movedSection(data: HomeDeals, words: PressWords): PressSection {
  const { t, locale, zone } = words;
  const { recent, files } = recentWork(data, locale, zone);
  return {
    key: "moved",
    title: t(files.length ? "daily.moved.awaiting" : "daily.moved.title"),
    groups: [
      {
        stories: [
          ...recent.map((milestone) => {
            const said = milestoneWords(milestone, data, words);
            return {
              title: said.name,
              aside: said.amount,
              meta: joined(said.when, said.step),
            };
          }),
          ...files.map(([, file]) => ({
            title: file.subject,
            aside: file.date,
            meta: joined(t("daily.moved.sent"), file.recipient),
          })),
        ],
      },
    ],
    foot: [],
  };
}

type Payments = Exclude<PressReads["payments"], "unread" | undefined>;

function overdueStories(
  { summary }: Payments,
  words: PressWords,
): PressStory[] {
  const { t, plural, locale } = words;
  const money = (total: { amount_minor: number; currency: string }) =>
    formatMoney(total.amount_minor, total.currency, locale);
  const aged = summary.long_overdue;
  const meta = joined(
    plural("payments.invoices", summary.invoice_count, {
      count: count(summary.invoice_count, words),
    }),
    plural("payments.customers", summary.company_count, {
      count: count(summary.company_count, words),
    }),
  );
  return [
    ...summary.totals.map((total, at) => ({
      title: t("payments.overdueIn", { currency: total.currency }),
      aside: money(total),
      meta: at === 0 ? meta : undefined,
    })),
    ...summary.customers.map((customer) => ({
      title: customer.company_name,
      aside: money(customer),
      meta: plural("payments.oldest", customer.oldest_days, {
        days: count(customer.oldest_days, words),
      }),
    })),
    ...(aged && aged.invoice_count > 0
      ? [
          {
            title: plural("payments.longOverdueOfThese", aged.invoice_count, {
              count: count(aged.invoice_count, words),
            }),
            aside: joined(...aged.totals.map(money)),
            text: summary.provider_name
              ? t("payments.checkWriteOff", { provider: summary.provider_name })
              : t("payments.checkWriteOffUnknown"),
          },
        ]
      : []),
  ];
}

/** What customers owe past its date, as the payments card says it. */
export function paymentsSection(
  payments: Payments | "unread",
  words: PressWords,
): PressSection {
  const { t, locale, zone } = words;
  const head = { key: "payments", title: t("payments.title") } as const;
  if (payments === "unread" || payments.failed)
    return { ...head, groups: [], foot: [t("daily.press.unread")] };
  const { summary } = payments;
  const shown = proven(summary);
  const owed = shown && !nothingOverdue(summary);
  return {
    ...head,
    groups: [{ stories: owed ? overdueStories(payments, words) : [] }],
    foot: lines(
      paymentsCaveat(summary, t),
      shown && !owed && t("payments.none"),
      syncedLine(summary, t, locale, zone),
    ),
  };
}
