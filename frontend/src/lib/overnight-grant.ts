// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "@composition/schema";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { api } from "../api/client";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { unwrap } from "./problem";
import { onLeavingToProve } from "./reauthentication";
import {
  readStored,
  readStoredJson,
  removeStored,
  STORAGE_KEYS,
  writeStored,
} from "./storage";
import { worklistKey } from "./workkeys";

// The rep's standing answer to "may an agent work as me overnight?". It is read
// and written once for the two places that ask: onboarding and Settings.

export type MyAgentGrant = components["schemas"]["MyAgentGrant"];
type Me = components["schemas"]["MeResponse"];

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

/** Answers for Home once, for a member who never did. A second tab or a late boot
 * may race the switch, so the server decides whether there is still no answer.
 * Never replay a rejected default. */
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
      home?.state !== "never_asked" ||
      attempted.current === member
    )
      return;
    attempted.current = member;
    mutate({ granted: true, home: true, initial: true });
  }, [member, grants.isSuccess, grants.isFetching, home?.state, mutate]);
}

/** What one flip answers: the Morning brief's agents, Home's, or both. */
export type GrantChoice = Readonly<{
  granted: boolean;
  brief?: boolean;
  home?: boolean;
  /** Home's default, which any answer already on file wins over. */
  initial?: boolean;
}>;

function agentsOf(choice: GrantChoice): readonly MyAgentGrant["spec"][] {
  return [
    ...(choice.brief ? OVERNIGHT_AGENTS : []),
    ...(choice.home ? (["home_review"] as const) : []),
  ];
}

/** Writes one answer. Granting mints the rep's own credential server-side;
 * withdrawing revokes it. Neither is a field this client could send. */
export function useSetAgentGrant() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const t = useT();
  return useMutation({
    mutationFn: async (choice: GrantChoice) => {
      const member = queryClient.getQueryData<Me>(["me"])?.user.id;
      const release =
        choice.granted && !choice.initial && member
          ? onLeavingToProve(() => keepGrant(member, choice))
          : undefined;
      try {
        for (const spec of agentsOf(choice)) {
          unwrap(
            await api.PUT("/me/agent-grants/{spec}", {
              params: { path: { spec } },
              body: choice.initial
                ? { granted: true, if_unanswered: true }
                : { granted: choice.granted },
            }),
          );
        }
      } finally {
        release?.();
      }
    },
    // Refreshed after a failure too. The first agent's write may have landed
    // before the second failed. The card must show the grants as they stand.
    onSettled: async (_data, _error, choice) => {
      if (choice.home) {
        await queryClient.resetQueries({ queryKey: worklistKey });
      }
      await queryClient.invalidateQueries({ queryKey: GRANTS_KEY });
    },
    onSuccess: (_data, choice) => {
      if (!choice.initial) toast.show(t("settings.saved"));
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

/** When the first of these standing answers stopped working, or undefined while
 * all of them do. */
function firstStop(
  grants: readonly (MyAgentGrant | undefined)[],
): string | undefined {
  return grants
    .filter((grant) => grant?.state === "granted")
    .flatMap((grant) => grant?.stopped_at ?? [])
    .sort((a, b) => Date.parse(a) - Date.parse(b))[0];
}

/**
 * The rep's one answer as the overnight agents stand on it. It reads as granted
 * only when every agent has the grant. A rep who answered before the sweep was
 * offered sees the question open and can answer it for both. Stopped and
 * outgrown differ from a decline, because the rep already agreed. Each names its
 * cause, since either leaves the 2am run without its work.
 */
export function grantStanding(grants: readonly MyAgentGrant[]) {
  const own = overnightGrants(grants);
  const granted = own.every((grant) => grant?.state === "granted");
  return {
    granted,
    stoppedAt: firstStop(own),
    outgrown: granted && outgrows(own),
  };
}

/** The same reading of the one agent behind Home. */
export function homeStanding(grant: MyAgentGrant | undefined) {
  const granted = grant?.state === "granted";
  return {
    granted,
    stoppedAt: firstStop([grant]),
    outgrown: granted && outgrows([grant]),
  };
}

function outgrows(grants: readonly (MyAgentGrant | undefined)[]): boolean {
  return (
    grants.every((grant) => grant?.credential_usable === true) &&
    grants.some((grant) => !grant?.credential_funds_agent)
  );
}

// Long enough for a provider's sign-in and second factor. A choice from an
// attempt the member gave up must not land on a later, unrelated visit.
const RESUMES_FOR_MS = 15 * 60 * 1000;

type KeptGrant = Readonly<{
  member: string;
  brief: boolean;
  home: boolean;
  keptAt: number;
}>;

function keepGrant(member: string, choice: GrantChoice): void {
  const kept: KeptGrant = {
    member,
    brief: choice.brief === true,
    home: choice.home === true,
    keptAt: Date.now(),
  };
  writeStored(STORAGE_KEYS.grantToResume, JSON.stringify(kept));
}

function asKeptGrant(value: unknown): KeptGrant | null {
  if (
    typeof value !== "object" ||
    value === null ||
    !("member" in value) ||
    !("brief" in value) ||
    !("home" in value) ||
    !("keptAt" in value)
  ) {
    return null;
  }
  const { member, brief, home, keptAt } = value;
  return typeof member === "string" && typeof keptAt === "number"
    ? { member, brief: brief === true, home: home === true, keptAt }
    : null;
}

/** Finishes what a member was turning on when they left to prove who they are.
 * It is tried once, and only for the member who chose it: the provider may have
 * signed in somebody else. */
export function useResumedGrant(member: string | undefined) {
  const { mutate } = useSetAgentGrant();
  useEffect(() => {
    if (!member) return;
    const kept = readStoredJson(STORAGE_KEYS.grantToResume, asKeptGrant);
    removeStored(STORAGE_KEYS.grantToResume);
    if (kept?.member !== member || Date.now() - kept.keptAt > RESUMES_FOR_MS)
      return;
    mutate({ granted: true, brief: kept.brief, home: kept.home });
  }, [member, mutate]);
}
