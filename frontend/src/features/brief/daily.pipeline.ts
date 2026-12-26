// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatMoneyWhole, formatNumber } from "../../format/format";
import type { Locale, PluralTranslator } from "../../i18n";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { openValue } from "../../lib/openvalue";

// Keep the region in the display name so otherwise identical opportunities stay distinct.
export function conciseDealName(name: string, shownCompany?: string): string {
  if (shownCompany && name.startsWith(`${shownCompany} · `)) {
    const subject = name.slice(shownCompany.length + 3).trim();
    if (subject) return subject;
  }
  return name.replace(/^deal\s*-\s*([A-Za-z]{2})\s*-\s*(?=\S)/i, "$1 · ");
}

export function pipelineValue(
  data: HomeDeals,
  rows: readonly HomeDealRow[],
  locale: Locale,
  plural: PluralTranslator,
): string | undefined {
  const { header, deals } = data;
  if (
    !header ||
    header.masked_amounts_left_out ||
    header.open_deals !== deals.length ||
    deals.some((row) => row.amount_masked)
  )
    return undefined;
  const amounts = rows.flatMap((row) => (row.amount ? [row.amount] : []));
  if (!amounts.length) return undefined;
  const totals: string[] = [];
  const groups = new Map<string, typeof amounts>();
  for (const a of amounts) {
    if (!a.currency) return undefined;
    const group = groups.get(a.currency) ?? [];
    group.push(a);
    groups.set(a.currency, group);
  }
  for (const group of groups.values()) {
    const sum = openValue(group, true);
    if (sum.kind !== "sum") return undefined;
    totals.push(formatMoneyWhole(sum.minor, sum.currency, locale));
  }
  const amount = totals.join(" · ");
  return amounts.length === rows.length
    ? amount
    : plural("daily.deals.total", rows.length, {
        priced: formatNumber(amounts.length, locale),
        count: formatNumber(rows.length, locale),
        amount,
      });
}
