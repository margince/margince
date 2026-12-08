// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { StageChip } from "../../../components/stagechip";
import { formatNumber } from "../../../format/format";
import { translatePlural, useLocale, useT } from "../../../i18n";
import type { Stage } from "../deals";
import { DealStageLadder } from "../deals.stepper";
import { outcomeTone } from "./dealhowitstands";
import { useStageTimes } from "./dealstagehistory";
import type { DealStandingInputs } from "./dealstanding";

/**
 * The deal's stage in its head, opening the pipeline: the days on each stage,
 * the move to any other, and Won and Lost. A move that asks first (a close, a
 * stage with its own questions) opens its dialog once the panel is put away.
 */
export function DealStageChip({
  inputs,
}: Readonly<{ inputs: DealStandingInputs }>) {
  const t = useT();
  const { deal, stages, ladder } = inputs;
  const subs = useStageSubs(inputs);
  const stage = stages.find((each) => each.id === deal.stage_id);
  const closed = deal.status === "won" || deal.status === "lost";
  if (!stage) {
    return null;
  }
  return (
    <StageChip name={t("deals.stage")} word={stage.name}>
      {(close) => (
        <DealStageLadder
          deal={deal}
          stages={stages}
          variant="bars"
          tone={closed ? outcomeTone(deal.status) : undefined}
          subs={subs}
          advancing={ladder.advancing}
          advanceRefused={ladder.advanceRefused}
          pipelineRetired={ladder.pipelineRetired}
          refusedReasonId={ladder.refusedReasonId}
          onAdvance={(to: Stage) => {
            close();
            ladder.onAdvance(to);
          }}
        />
      )}
    </StageChip>
  );
}

// The line under each rung: how many days the deal spent there. The history
// is a human's read only, so for any other reader no rung has a line.
function useStageSubs(
  inputs: DealStandingInputs,
): ReadonlyMap<string, ReactNode> {
  const { locale } = useLocale();
  const times = useStageTimes(inputs);
  return new Map(
    [...(times ?? [])].map(([id, time]) => [
      id,
      translatePlural(
        locale,
        time.current ? "standing.daysNow" : "standing.days",
        time.days,
        { count: formatNumber(time.days, locale) },
      ),
    ]),
  );
}
