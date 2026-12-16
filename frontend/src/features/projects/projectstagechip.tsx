// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  isProjectPhase,
  PHASE_LABEL,
  type ProjectPhase,
} from "../../components/projectform";
import { StageChip } from "../../components/stagechip";
import { formatNumber } from "../../format/format";
import { PROJECT_PHASES } from "../../format/projectphase";
import { type Locale, useLocale, usePlural, useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { PhaseStepper } from "./projectphase";
import type { Project360 } from "./projectsections";
import { phaseTimes } from "./projectstanding";

/**
 * The project's phase in its head, opening the phase ladder. The ladder shows
 * the days spent in each phase and the move to another, whose dialog opens
 * once the panel is put away. A reader who may not move it reads the phases.
 */
export function ProjectStageChip({
  view,
  refusedReasonId,
  onMove,
}: Readonly<{
  view: Project360;
  // The page's sentence on why no move is offered.
  refusedReasonId?: string;
  // Absent for a reader who may not move the project.
  onMove?: (to: ProjectPhase) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const phase = view.project.phase;
  return (
    <StageChip
      name={t("project.phaseLabel")}
      word={t(labelFor(PHASE_LABEL, phase))}
    >
      {(close) => (
        <PhaseStepper
          variant="bars"
          phase={phase}
          subs={phaseSubs(view, plural, locale)}
          refusedReasonId={refusedReasonId}
          pending={false}
          onMove={
            onMove &&
            ((to) => {
              close();
              onMove(to);
            })
          }
        />
      )}
    </StageChip>
  );
}

// The days under each phase ("9 days", "18 days · now") and a dash for a
// phase the project has not reached. Closed is a way out, not a rung.
function phaseSubs(
  view: Project360,
  plural: ReturnType<typeof usePlural>,
  locale: Locale,
): Partial<Record<ProjectPhase, ReactNode>> {
  const subs: Partial<Record<ProjectPhase, ReactNode>> = {};
  for (const phase of PROJECT_PHASES) {
    if (phase !== "closed") {
      subs[phase] = "—";
    }
  }
  for (const [phase, time] of phaseTimes(view)) {
    if (!isProjectPhase(phase)) {
      continue;
    }
    subs[phase] = plural(
      time.current ? "standing.daysNow" : "standing.days",
      time.days,
      { count: formatNumber(time.days, locale) },
    );
  }
  return subs;
}
