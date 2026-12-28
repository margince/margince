// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { describedByIds } from "../../design-system/describedby";
import { Field } from "../../design-system/field";
import { Select } from "../../design-system/select";
import { lockReasonOr, useRefusalId } from "../../format/settinglocks";
import { useT } from "../../i18n";
import {
  type RoutingRead,
  refreshAfterBindingSaved,
} from "../../lib/ai-routing-query";
import { readLatest, writeTaskDecision } from "./ai-binding-write";
import type { DecisionTier } from "./ai-routing-slice";

// Which decision model a task asks first. It lives in the routing document,
// not in the task overrides. So it saves through the routing write, held to the
// tier the sheet opened on as a lane edit is.

export function isDecisionTier(value: string): value is DecisionTier {
  return value === "default" || value === "premium";
}

/** The picker; `refusedBy` is the id of the sentence saying why it may not change. */
export function DecisionTierField({
  tier,
  refusedBy,
  busy,
  onChange,
}: Readonly<{
  tier: DecisionTier;
  refusedBy: string | undefined;
  busy: boolean;
  onChange: (tier: DecisionTier) => void;
}>) {
  const t = useT();
  return (
    <Field
      label={t("aiTaskSheet.decisionTier")}
      hint={t("aiTaskSheet.decisionTierHelp")}
    >
      {(control) => (
        <Select
          {...control}
          aria-describedby={describedByIds(
            control["aria-describedby"],
            refusedBy,
          )}
          value={tier}
          disabled={busy || refusedBy !== undefined}
          options={[
            {
              value: "default",
              label: t("aiTaskSheet.decisionTier.default"),
            },
            {
              value: "premium",
              label: t("aiTaskSheet.decisionTier.premium"),
            },
          ]}
          onChange={(value) => {
            if (isDecisionTier(value)) onChange(value);
          }}
        />
      )}
    </Field>
  );
}

export function useSaveTaskDecision() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (vars: {
      task: string;
      base: DecisionTier;
      edit: DecisionTier;
    }) =>
      writeTaskDecision(
        () => readLatest(queryClient),
        vars.task,
        vars.base,
        vars.edit,
      ),
    onSuccess: async (saved) => {
      await refreshAfterBindingSaved(queryClient, saved);
    },
  });
}

/**
 * The sheet's tier: what it shows and whether the reader changed it. Its save
 * runs `then` once the tier is stored, or at once when it is unchanged.
 */
export function useTaskDecisionTier(
  route: components["schemas"]["AiFeatureRoute"],
) {
  // A stored tier stands in for the opened one until the route is read again.
  // So a retry after a failed second save does not read its own tier as moved.
  const [stored, setStored] = useState<DecisionTier | null>(null);
  const opened = stored ?? route.decision_tier ?? "default";
  const [edit, setTier] = useState<DecisionTier | null>(null);
  const tier = edit ?? opened;
  // Only a task that asks a decision model has a tier to choose.
  const asked = route.decides === true;
  const changed = asked && tier !== opened;
  const save = useSaveTaskDecision();
  const saveThen = (then: () => void) => {
    if (!changed) {
      then();
      return;
    }
    save.mutate(
      { task: route.task, base: opened, edit: tier },
      {
        onSuccess: (_, { edit: savedTier }) => {
          setStored(savedTier);
          setTier(null);
          then();
        },
      },
    );
  };
  return { tier, setTier, asked, changed, save, saveThen };
}

/**
 * The sheet's picker: absent for a task that asks no decision model, refused
 * while the routing is unread or locked.
 */
export function TaskTierChoice({
  tier,
  routing,
  refusedBy,
  busy,
}: Readonly<{
  tier: ReturnType<typeof useTaskDecisionTier>;
  routing: RoutingRead["routing"] | undefined;
  /** The id of the sheet's sentence, where it refuses the tier too. */
  refusedBy: string | undefined;
  busy: boolean;
}>) {
  const t = useT();
  const lock = lockReasonOr(routing?.locks, "ai.routing", t, undefined);
  const lockId = useRefusalId(refusedBy ? undefined : lock);
  if (!tier.asked) return null;
  return (
    <>
      {lockId && (
        <p id={lockId} className="t-caption">
          {lock}
        </p>
      )}
      <DecisionTierField
        tier={tier.tier}
        refusedBy={refusedBy ?? lockId}
        busy={busy || routing === undefined}
        onChange={tier.setTier}
      />
    </>
  );
}
