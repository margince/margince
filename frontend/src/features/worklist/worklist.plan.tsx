// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import { useSetCommitmentState } from "../../lib/weeklyplan.queries";
import { TeamPlanReview } from "./brief.teamplan";
import type { WorklistItem } from "./worklist.queries";

/** Whether the reader may tick this commitment done: it is theirs to write. */
export function useSettlesPlan(item: WorklistItem): boolean {
  const canEdit = useCanWrite("weekly_plan", "update");
  const me = useMe(item.source === "weekly_commitment").data?.user.id;
  return canEdit && me !== undefined && item.owner?.id === me;
}

export function PlanWorkActions({ item }: Readonly<{ item: WorklistItem }>) {
  const settles = useSettlesPlan(item);
  return (
    <>
      <PlanOpen item={item} />
      {settles && <PlanDone item={item} />}
    </>
  );
}

/** The plan the commitment stands in: the reader's own, or a colleague's. */
export function PlanOpen({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const me = useMe();
  if (!me.data) return null;
  if (item.owner?.id && item.owner.id !== me.data.user.id) {
    return (
      <TeamPlanReview owner={item.owner.id} name={item.owner.label ?? ""} />
    );
  }
  return (
    <Button
      action="open"
      onClick={() =>
        navigate({ screen: "home" }, new Map([["view", "weekly"]]))
      }
    >
      {t("brief.plan.open")}
    </Button>
  );
}

export function PlanDone({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const settle = useSetCommitmentState();
  return (
    <>
      <Button
        action="done"
        pending={settle.isPending}
        onClick={() => settle.mutate({ id: item.id, state: "done" })}
      >
        {t("plan.state.done")}
      </Button>
      <ErrorLine error={settle.error} inline />
    </>
  );
}
