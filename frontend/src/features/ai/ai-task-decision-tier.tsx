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

/** The picker; refusal is why the routing document may not change here. */
export function DecisionTierField({
  tier,
  refusal,
  refusedBy,
  busy,
  onChange,
}: Readonly<{
  tier: DecisionTier;
  refusal: string | undefined;
  /** The id of a sentence already on the sheet that refuses this too. */
  refusedBy?: string;
  busy: boolean;
  onChange: (tier: DecisionTier) => void;
}>) {
  const t = useT();
  const reasonId = useRefusalId(refusal);
  return (
    <>
      {reasonId ? (
        <p id={reasonId} className="t-caption">
          {refusal}
        </p>
      ) : null}
      <Field
        label={t("aiTaskSheet.decisionTier")}
        hint={t("aiTaskSheet.decisionTierHelp")}
      >
        {(control) => (
          <Select
            {...control}
            aria-describedby={describedByIds(
              control["aria-describedby"],
              reasonId ?? refusedBy,
            )}
            value={tier}
            disabled={busy || refusal !== undefined || refusedBy !== undefined}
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
    </>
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
  refusedBy: string | undefined;
  busy: boolean;
}>) {
  const t = useT();
  if (!tier.asked) return null;
  return (
    <DecisionTierField
      tier={tier.tier}
      refusal={lockReasonOr(routing?.locks, "ai.routing", t, undefined)}
      refusedBy={refusedBy}
      busy={busy || routing === undefined}
      onChange={tier.setTier}
    />
  );
}
