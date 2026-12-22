// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "@composition/schema";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { api } from "../api/client";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { unwrap } from "./problem";
import { readStored, removeStored, STORAGE_KEYS, writeStored } from "./storage";
import { worklistKey } from "./workkeys";

// The rep's standing answer to "may an agent work as me overnight?". It is read
// and written once for the two places that ask: onboarding and Settings.

export type MyAgentGrant = components["schemas"]["MyAgentGrant"];

/** The morning brief is the agent a rep recognises by name. */
export const MORNING_BRIEF = "morning_brief" as const;

/** The sweep that feeds the brief. The runner starts each agent only for a rep
 * who granted that agent, so the one answer is written for both. */
export const OVERNIGHT_AT_RISK_SWEEP = "overnight_at_risk_sweep" as const;

export const OVERNIGHT_AGENTS = [
  MORNING_BRIEF,
  OVERNIGHT_AT_RISK_SWEEP,
] as const;

const GRANTS_KEY = ["agent-grants"] as const;

// A real OAuth "allow" leaves the page for the provider's consent screen, so
// React state does not survive the trip back. The answer has to, or an opt-out
// is silently reversed: the remounted step grants at its preselected default.
//
// Same mechanism and scope as the OAuth attempt mark beside it
// (`onboarding-connect-panels.tsx`): sessionStorage, owned by the one tab that
// started the trip.

/** Remembers the rep's answer across the OAuth round trip. */
export function rememberOvernightChoice(wanted: boolean): void {
  writeStored(STORAGE_KEYS.overnightChoice, wanted ? "yes" : "no");
}

/** The remembered answer, or undefined when this tab has none. Undefined is
 * distinct from `false`: it means "not answered here", which is what makes the
 * preselected default correct rather than an override of an opt-out. */
export function rememberedOvernightChoice(): boolean | undefined {
  const stored = readStored(STORAGE_KEYS.overnightChoice);
  return stored === null ? undefined : stored === "yes";
}

/** Drops the mark once the step has acted on it, so a later visit to
 * onboarding in the same tab starts from the default. */
export function forgetOvernightChoice(): void {
  removeStored(STORAGE_KEYS.overnightChoice);
}

/** Reads every scheduled agent's standing answer for the signed-in rep. */
export function useAgentGrants(enabled = true) {
  return useQuery({
    queryKey: GRANTS_KEY,
    enabled,
    queryFn: async () => {
      const data = unwrap(await api.GET("/me/agent-grants"));
      return data.data;
    },
  });
}

/** A second tab or a late boot may race the switch. Only the server decides
 * whether this seller still has no answer. Never replay a rejected default. */
export function useHomeReviewDefault(member: string | undefined) {
  const grants = useAgentGrants(!!member);
  const { mutate } = useSetAgentGrant();
  const attempted = useRef<string | undefined>(undefined);
  const home = grants.data?.find((grant) => grant.spec === "home_review");
  useEffect(() => {
    if (!member) {
      attempted.current = undefined;
      return;
    }
    if (
      !grants.isSuccess ||
      grants.isFetching ||
      (home?.state !== "never_asked" && !home?.default_renewable) ||
      attempted.current === member
    )
      return;
    attempted.current = member;
    mutate("home-default");
  }, [
    member,
    grants.isSuccess,
    grants.isFetching,
    home?.state,
    home?.default_renewable,
    mutate,
  ]);
}

/** Writes one answer. Granting mints the rep's own credential server-side;
 * withdrawing revokes it. Neither is a field this client could send. */
export function useSetAgentGrant() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const t = useT();
  return useMutation({
    mutationFn: async (
      choice: boolean | { review: boolean } | "home-default",
    ) => {
      const granted =
        typeof choice === "boolean"
          ? choice
          : choice === "home-default" || choice.review;
      const agents =
        typeof choice === "boolean"
          ? OVERNIGHT_AGENTS
          : (["home_review"] as const);
      for (const spec of agents) {
        unwrap(
          await api.PUT("/me/agent-grants/{spec}", {
            params: { path: { spec } },
            body:
              choice === "home-default"
                ? { granted: true, if_unanswered: true }
                : { granted },
          }),
        );
      }
    },
    // Refreshed after a failure too. The first agent's write may have landed
    // before the second failed. The card must show the grants as they stand.
    onSettled: async (_data, _error, choice) => {
      if (typeof choice !== "boolean") {
        await queryClient.resetQueries({ queryKey: worklistKey });
      }
      await queryClient.invalidateQueries({ queryKey: GRANTS_KEY });
    },
    onSuccess: (_data, choice) => {
      if (choice !== "home-default") toast.show(t("settings.saved"));
    },
  });
}

/** The grant of each overnight agent, in the order the agents are written, or
 * undefined for an agent the list does not hold. */
export function overnightGrants(
  grants: readonly MyAgentGrant[],
): (MyAgentGrant | undefined)[] {
  return OVERNIGHT_AGENTS.map((spec) =>
    grants.find((grant) => grant.spec === spec),
  );
}

/**
 * The rep's one answer as the overnight agents stand on it. It reads as granted
 * only when every agent has the grant. A rep who answered before the sweep was
 * offered sees the question open and can answer it for both. Lapsed and
 * outgrown differ from a decline, because the rep already agreed. Each names its
 * cause, since either degrades the 2am run silently.
 */
export function grantStanding(grants: readonly MyAgentGrant[]) {
  const own = overnightGrants(grants);
  const granted = own.every((grant) => grant?.state === "granted");
  return {
    granted,
    lapsed: granted && own.some((grant) => !grant?.credential_usable),
    outgrown:
      granted &&
      own.every((grant) => grant?.credential_usable === true) &&
      own.some((grant) => !grant?.credential_funds_agent),
  };
}
