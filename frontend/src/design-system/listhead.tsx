// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { openingCase } from "../format/collate";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { useFoldedViewport } from "../lib/viewport";
import { OverflowMenu } from "./atoms";
import type { ListOrder } from "./listtable.query";

/** Whether a count has words: rows to count, or an order to name. */
export function countSays(total: number, ordered = false): boolean {
  return total > 0 || ordered;
}

/** The rows on screen out of the set, and whether the set is only the rows loaded. */
export type PageRange = Readonly<{
  first: number;
  last: number;
  total: number;
  /**
   * The server holds pages past the ones counted. `total` is then how many rows
   * have been LOADED, not how many exist, and the words say which it is.
   */
  more?: boolean;
}>;

/**
 * A list header's verbs: the one primary verb, and every other verb behind ⋯.
 *
 * Folded, the primary goes behind ⋯ too. The same nodes move into the menu,
 * and nothing is rendered twice. So a verb that opens a dialog still has a
 * place to hand focus back to, and a screen reader never meets one name twice.
 * The menu keeps its items mounted: a list's create reads its opening state
 * once at mount, so a deferred one would leave `#/<screen>/new` with no form.
 */
export function HeadActions({
  primary,
  more,
}: Readonly<{ primary?: ReactNode; more?: ReactNode }>) {
  const t = useT();
  const folded = useFoldedViewport();
  if (!primary && !more) {
    return null;
  }
  const menu = (items: ReactNode) => (
    <OverflowMenu label={t("list.headActions")} glyphs="action" keepMounted>
      {items}
    </OverflowMenu>
  );
  return (
    <span className="lt-actions">
      {folded ? (
        menu(
          <>
            {primary}
            {more}
          </>,
        )
      ) : (
        <>
          {more && menu(more)}
          {primary}
        </>
      )}
    </span>
  );
}

/**
 * A head's tally: how many rows the set holds and its order, as "153 contacts ·
 * sorted by Name" or "18 leads · most urgent first". Which rows are on screen
 * is the pager's to say, in the foot.
 */
export function TallyLine({
  total,
  unit,
  more = false,
  scope,
  order,
}: Readonly<{
  total: number;
  /** The rows' noun in the plural, as the list's `unit`. */
  unit: string;
  /** `total` counts only the rows loaded so far; the server holds more. */
  more?: boolean;
  /** What the counted rows belong to, when the list reads one part of a set (a pipeline). */
  scope?: string;
  order?: ListOrder;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const count = formatNumber(total, locale);
  const tally = more
    ? plural("table.countLoaded", total, { count })
    : plural("table.count", total, { count, unit });
  const scoped = scope ? t("table.rangeIn", { range: tally, scope }) : tally;
  // An empty list says why in its body, so a zero here would only repeat it.
  const counted = total === 0 ? "" : scoped;
  if (!order) {
    return counted || null;
  }
  const said =
    "words" in order
      ? order.words
      : t("table.sortedBy", { column: order.column });
  return counted ? `${counted} · ${said}` : openingCase(said, locale);
}

// No pager and no count over a list with nothing in it: the body says why.
export function settledWithoutRows({
  bodyOwnsPaging,
  bodyEmpty,
  failed,
  pending,
  rows,
}: Readonly<{
  bodyOwnsPaging: boolean;
  bodyEmpty: boolean;
  failed: boolean;
  pending: boolean;
  rows: number;
}>): boolean {
  if (bodyOwnsPaging) {
    return bodyEmpty || (failed && rows === 0);
  }
  return !pending && rows === 0;
}

// The head's tally, or none while it has nothing to say.
export function tallyOf(
  range: PageRange,
  unit: string,
  scope: string | undefined,
  order: ListOrder | undefined,
  pending: boolean,
): ReactNode {
  return !pending && countSays(range.total, order !== undefined) ? (
    <TallyLine
      total={range.total}
      more={range.more}
      unit={unit}
      scope={scope}
      order={order}
    />
  ) : undefined;
}

export function headCount(
  noRows: boolean,
  bodyOwnsPaging: boolean,
  bodyCount: ReactNode,
  range: ReactNode,
): ReactNode {
  if (noRows) {
    return undefined;
  }
  return bodyOwnsPaging ? bodyCount : range;
}
