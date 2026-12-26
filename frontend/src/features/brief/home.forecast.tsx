// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ProbabilityRing } from "../../design-system/probabilityring";
import { ReadOnlyValue } from "../../design-system/readonlyvalue";
import { ScoreWords } from "../../design-system/scorewords";
import { formatPercent } from "../../format/percent";
import { useLocale, useT } from "../../i18n";
import { probabilityReason } from "../../lib/dealprobability";
import type { HomeDealRow } from "../../lib/homedeals";

/**
 * The deal's win chance with the reason for it. `words` sets it as one figure
 * of the page's own type. Its reason opens on hover, focus and touch.
 * `meter` adds the thin line that fills with it.
 */
export function HomeForecast({
  row,
  words,
}: Readonly<{ row: HomeDealRow; words?: "plain" | "meter" }>) {
  const t = useT();
  const { locale } = useLocale();
  if (row.win_probability == null) return null;
  const reason = probabilityReason(
    {
      status: "open",
      win_probability: row.win_probability,
      win_probability_source: row.win_probability_source,
      stage_win_probability: row.win_chance?.typed,
      win_chance: row.win_chance,
    },
    { stageName: undefined, t, locale, editable: false },
  );
  const text = reason ?? t("deal.winChance.unavailable");
  if (words) {
    return (
      <ReadOnlyValue reason={text}>
        <ScoreWords
          percent={row.win_probability}
          meter={words === "meter"}
          figure={formatPercent(row.win_probability / 100, locale)}
        >
          {t(
            words === "meter" ? "daily.lead.probability" : "daily.deals.chance",
          )}
        </ScoreWords>
      </ReadOnlyValue>
    );
  }
  return (
    <div className="t-caption">
      <ProbabilityRing percent={row.win_probability} /> {text}
    </div>
  );
}
