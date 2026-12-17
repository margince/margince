// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { InfoTip } from "../../design-system/infotip";
import { ProbabilityRing } from "../../design-system/probabilityring";
import { useLocale, useT } from "../../i18n";
import { probabilityReason } from "../../lib/dealprobability";
import type { HomeDealRow } from "../../lib/homedeals";

export function HomeForecast({
  row,
  compact,
}: Readonly<{ row: HomeDealRow; compact?: boolean }>) {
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
  const text = [t("deal.winChance.atReview"), reason].join(" ");
  const estimate =
    row.win_probability_source === "stage" && row.win_chance?.evidence_n === 0;
  const ring = estimate ? (
    t("daily.deals.estimate")
  ) : (
    <ProbabilityRing percent={row.win_probability} />
  );
  return compact ? (
    <span>
      {ring} <InfoTip label={t("deal.winProbability.why")} text={text} />
    </span>
  ) : (
    <div className="t-caption">
      {ring} {text}
    </div>
  );
}
