// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";

type Health = components["schemas"]["AiHealth"];

/** The health of the rung a task starts on. */
export function laneRung(health: Health, rung: string) {
  return health.rungs.find((r) => r.tier === rung);
}

export type LaneKeyGap = components["schemas"]["AiLaneNeedingAKey"];

/**
 * The key the lane a task starts on is missing, when its saved binding cannot
 * run without one.
 *
 * Keyed by the same lane name as laneRung. A saved binding that is not the one
 * answering then lines up with the rung reporting the answering.
 */
export function laneKeyGap(
  lanes: readonly LaneKeyGap[] | undefined,
  rung: string,
) {
  return lanes?.find((l) => l.lane === rung);
}

/**
 * How the lane a task starts on is answering, as the pill the providers list
 * uses for its own state. A decision-first task starts on the decision model,
 * so that is the lane it reports; every other task reports its leading tier.
 *
 * Silent when the reader has no health read, since an absent pill is not
 * "healthy", and grey, not green, for a lane that took no calls in the window.
 */
export function TaskState({
  health,
  startRung,
}: Readonly<{
  health: Health | undefined;
  startRung: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (!health) return null;
  const rung = laneRung(health, startRung);
  if (!rung) {
    return (
      <Badge>
        {t("aiHealth.noCalls", {
          hours: formatNumber(health.window_hours, locale),
        })}
      </Badge>
    );
  }
  return rung.healthy ? (
    <Badge tone="success">{t("aiHealth.answering")}</Badge>
  ) : (
    <Badge tone="danger">{t("aiHealth.notAnswering")}</Badge>
  );
}
