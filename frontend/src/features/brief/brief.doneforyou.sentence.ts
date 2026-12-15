// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readsAsFloor } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import type { PluralBase, Words } from "../../i18n";
import type { HomeDone, HomeDoneDeal } from "../../lib/homedone";

type Kind = HomeDoneDeal["kinds"][number];

// The order the sentence names kinds in, and the phrase each one counts.
const PHRASES: ReadonlyArray<readonly [Kind, PluralBase]> = [
  ["deal_close_date", "brief.done.did.closeDate"],
  ["stage_move", "brief.done.did.stage"],
  ["deal_amount", "brief.done.did.amount"],
  ["deal_probability", "brief.done.did.probability"],
  ["close_lost", "brief.done.did.lost"],
  ["deal_open", "brief.done.did.opened"],
  ["deal_revive", "brief.done.did.revived"],
];

/**
 * One sentence naming what Margince changed: each kind of change with its
 * count of deals, then the changes outside the listed deals. Undefined when
 * the read holds none.
 */
export function doneSentence(
  data: HomeDone,
  { t, plural, locale }: Words,
): string | undefined {
  // A count the read cut short is "at least 2" in prose; "2+" is a table's mark.
  const counted = (value: number, floor: boolean) => {
    const figure = formatNumber(value, locale);
    return readsAsFloor(floor, value)
      ? t("brief.done.atLeast", { count: figure })
      : figure;
  };
  const deals = new Map<Kind, number>();
  for (const deal of data.deals) {
    for (const kind of deal.kinds) deals.set(kind, (deals.get(kind) ?? 0) + 1);
  }
  const parts = PHRASES.flatMap(([kind, base]) => {
    const count = deals.get(kind) ?? 0;
    return count === 0
      ? []
      : plural(base, count, {
          count: counted(count, data.truncated),
        });
  });
  const small = data.maintenance;
  if (small.count > 0) {
    parts.push(
      plural("brief.done.did.small", small.count, {
        count: counted(small.count, small.is_floor),
      }),
    );
  }
  if (parts.length === 0) return undefined;
  return t("brief.done.summary", {
    changes: listFormat(locale, { style: "long", type: "conjunction" }).format(
      parts,
    ),
  });
}
