// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useUrlParams } from "../../lib/urlstate";
import { PlanSection } from "./brief.plan";
import {
  PlanConstraints,
  usePlanConstraintsShown,
} from "./brief.plan.contract";
import { TeamWeeklySection } from "./brief.teamweekly";
import { WeeklySection } from "./brief.weekly";

/** The Margince Weekly under its masthead: a rep's own week, or a team's. */
export function WeeklyPage({ team }: Readonly<{ team?: string }>) {
  const [params] = useUrlParams();
  // A piece handed over empty still takes its place in the column.
  const constraintsShown = usePlanConstraintsShown();
  if (team)
    return <TeamWeeklySection teamId={team} week={params.get("week")} />;
  return (
    <WeeklySection
      plan={<PlanSection withContract={false} />}
      constraints={constraintsShown ? <PlanConstraints /> : undefined}
    />
  );
}
