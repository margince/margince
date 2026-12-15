// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatNumber } from "../../../format/format";
import { type Locale, type Translator, translatePlural } from "../../../i18n";

type CloseProse = Readonly<{
  date: string;
  daysLeft?: number;
  provisional: boolean;
}>;

/** An open deal's close day, for its sentence; a closed deal's has a signal of its own. */
export function closeProseOf(
  deal: Readonly<{ status: string; close_date_provisional?: boolean | null }>,
  close: Readonly<{ date?: string; daysLeft?: number }>,
): CloseProse | undefined {
  if (!close.date || deal.status !== "open") return undefined;
  return {
    date: close.date,
    daysLeft: close.daysLeft,
    provisional: Boolean(deal.close_date_provisional),
  };
}

/** The close day as a sentence: passed, moved by the nightly run, or set. */
function closeSentence(close: CloseProse, t: Translator): string {
  const { date } = close;
  if (close.daysLeft !== undefined && close.daysLeft < 0) {
    return t("focus.prose.close.passed", { date });
  }
  return close.provisional
    ? t("focus.prose.close.provisional", { date })
    : t("focus.prose.close.on", { date });
}

/** "The deal is worth €64k, with a 40% chance to win. It is set to close on 20 Dec." */
export function valueSentence(
  {
    money,
    odds,
    withheld,
  }: Readonly<{ money?: string; odds?: string; withheld: boolean }>,
  close: CloseProse | undefined,
  t: Translator,
): string {
  const worth = worthSentence(money, odds, withheld, t);
  return close ? `${worth} ${closeSentence(close, t)}` : worth;
}

function worthSentence(
  money: string | undefined,
  odds: string | undefined,
  withheld: boolean,
  t: Translator,
): string {
  if (withheld) return t("focus.prose.value.notShown");
  if (money && odds) return t("focus.prose.value.worthOdds", { money, odds });
  if (money) return t("focus.prose.value.worth", { money });
  if (odds) return t("focus.prose.value.unpricedOdds", { odds });
  return t("focus.prose.value.unpriced");
}

/** "It has sat in Proposal for 12 days." */
export function stageSentence(
  stage: string,
  days: number | undefined,
  { t, locale }: Readonly<{ t: Translator; locale: Locale }>,
): string {
  if (!days) return t("focus.prose.stage.in", { stage });
  return translatePlural(locale, "focus.prose.stage.for", days, {
    stage,
    count: formatNumber(days, locale),
  });
}
