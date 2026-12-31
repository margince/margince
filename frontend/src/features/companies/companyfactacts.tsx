// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type RefObject, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural } from "../../i18n";
import { factChecks } from "../../lib/factview";
import { unwrap } from "../../lib/problem";
import { useFocusLanding } from "./companyfactfocus";
import type { CompanyFact, FactVerbActs } from "./companyfactparts";
import { factsKey, settleFacts } from "./companyfacts.query";
import { isTechnicalFact } from "./companytechnical";
import { factClaim } from "./evidenceverdict";

type Company = components["schemas"]["Company"];
type FactAct = "confirm" | "remove";

export type FactActs = FactVerbActs &
  Readonly<{
    /** Why the last write to a fact failed, by fact id. */
    refused: ReadonlyMap<string, unknown>;
    /** The act that runs over the ticked rows now. */
    bulk?: FactAct;
    /** How many ticked rows the last bulk act could not write. */
    fell?: Readonly<{ act: FactAct; count: number }>;
    forget: () => void;
    confirmTicked: (facts: readonly CompanyFact[]) => Promise<boolean>;
    removeTicked: (facts: readonly CompanyFact[]) => void;
  }>;

type FactWrite = Readonly<{
  company: Readonly<{ id: string; is_anchor: boolean }>;
  act: FactAct;
  facts: readonly CompanyFact[];
}>;

export type Asked = Readonly<{
  facts: readonly CompanyFact[];
  ticked: boolean;
}>;

/** What the acts ask the reader first, for `FactDialogs` to draw. */
export type FactAsks = Readonly<{
  correcting?: CompanyFact;
  correctOpen: boolean;
  onCorrectClosed: () => void;
  onCorrected: (fact: CompanyFact) => void;
  removing?: Asked;
  removeOpen: boolean;
  onRemoveClosed: (asked: Asked) => void;
  onRemoveConfirmed: (asked: Asked) => void;
}>;

const LEFT_LABELS = {
  confirm: "co.facts.confirmedLeft",
  correct: "co.facts.correctedLeft",
  remove: "co.facts.removedLeft",
} as const;

/**
 * Confirm, correct and remove for the facts of the chapter that holds `anchor`,
 * with what they ask first and the count left to check, in words.
 */
export function useFactActs({
  company,
  anchor,
}: Readonly<{ company: Company; anchor: RefObject<HTMLElement | null> }>): {
  acts: FactActs;
  said: string;
  asks: FactAsks;
} {
  const plural = usePlural();
  const toast = useToast();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<ReadonlyMap<string, FactAct>>(new Map());
  const [refused, setRefused] = useState<ReadonlyMap<string, unknown>>(
    new Map(),
  );
  const [bulk, setBulk] = useState<FactAct>();
  const [fell, setFell] = useState<FactActs["fell"]>();
  const [said, setSaid] = useState("");
  const [correcting, setCorrecting] = useState<CompanyFact>();
  const [correctOpen, setCorrectOpen] = useState(false);
  const [removing, setRemoving] = useState<Asked>();
  const [removeOpen, setRemoveOpen] = useState(false);
  const holder = { id: company.id, is_anchor: company.is_anchor ?? false };
  const arm = useFocusLanding(
    anchor,
    busy.size > 0 || correctOpen || removeOpen,
  );

  // One request at a time, and one settle after the last of them.
  const write = useMutation({
    mutationFn: async ({ company: held, act, facts }: FactWrite) => {
      const failed = new Map<string, unknown>();
      for (const fact of facts) {
        try {
          await (act === "confirm"
            ? factClaim(held.id, fact).confirmPath()
            : removeFact(held.id, fact));
        } catch (error) {
          failed.set(fact.id, error);
        }
      }
      return failed;
    },
    // Waits for the facts alone: a refusal must not wait for a slow reading.
    onSettled: (_failed, _error, sent) => {
      void settleFacts(queryClient, sent.company);
      return queryClient.invalidateQueries(
        { queryKey: factsKey(sent.company.id) },
        { cancelRefetch: false },
      );
    },
  });

  const say = (
    act: keyof typeof LEFT_LABELS,
    done: ReadonlySet<string>,
  ): void => {
    const held =
      queryClient.getQueryData<CompanyFact[]>(factsKey(company.id)) ?? [];
    const left = factChecks(
      held.filter((fact) => !isTechnicalFact(fact)),
      locale,
    ).filter((check) => !done.has(check.fact.id)).length;
    setSaid(
      plural(LEFT_LABELS[act], left, { count: formatNumber(left, locale) }),
    );
  };

  // Takes the facts the list no longer holds out of the failures: somebody
  // else removed them, so there is nothing left to try again.
  const leaveGone = (failed: Map<string, unknown>): ReadonlySet<string> => {
    const held = queryClient.getQueryData<CompanyFact[]>(factsKey(company.id));
    const listed = new Set(held?.map((fact) => fact.id) ?? failed.keys());
    const gone = new Set([...failed.keys()].filter((id) => !listed.has(id)));
    for (const id of gone) failed.delete(id);
    return gone;
  };

  const run = async (
    act: FactAct,
    { facts, ticked }: Asked,
  ): Promise<ReadonlyMap<string, unknown>> => {
    setSaid("");
    setFell(undefined);
    setRefused((held) => without(held, facts));
    setBusy((held) => {
      const next = new Map(held);
      for (const fact of facts) next.set(fact.id, act);
      return next;
    });
    if (ticked) setBulk(act);
    const failed = await write.mutateAsync({ company: holder, act, facts });
    setBusy((held) => without(held, facts));
    if (ticked) setBulk(undefined);
    const gone = leaveGone(failed);
    if (ticked && failed.size > 0) setFell({ act, count: failed.size });
    // A remove got what it asked for from a fact that was gone already.
    if (act === "confirm" && gone.size > 0) {
      const count = { count: formatNumber(gone.size, locale) };
      toast.show(plural("co.facts.alreadyGone", gone.size, count), {
        tone: "info",
      });
    }
    const done = new Set(
      facts
        .filter((fact) => !failed.has(fact.id))
        .filter((fact) => act === "remove" || !gone.has(fact.id))
        .map((fact) => fact.id),
    );
    if (done.size > 0) say(act, done);
    return failed;
  };

  const confirm = async (asked: Asked) => {
    arm(asked.facts, "stays");
    const failed = await run("confirm", asked);
    setRefused((held) => new Map([...held, ...failed]));
    return failed.size === 0;
  };

  const ask = (asked: Asked) => {
    arm(asked.facts, "leaves");
    setRefused((held) => without(held, asked.facts));
    setRemoving(asked);
    setRemoveOpen(true);
  };

  const remove = async (asked: Asked) => {
    const failed = await run("remove", asked);
    setRefused((held) => new Map([...held, ...failed]));
    // A single refusal is answered where it was asked; many are told row by row.
    if (failed.size === 0 || asked.ticked) setRemoveOpen(false);
  };

  return {
    acts: {
      busy,
      refused,
      bulk,
      fell,
      forget: () => {
        setRefused(new Map());
        setFell(undefined);
      },
      confirm: (facts) => confirm({ facts, ticked: false }),
      confirmTicked: (facts) => confirm({ facts, ticked: true }),
      correct: (fact) => {
        arm([fact], "stays");
        setSaid("");
        setCorrecting(fact);
        setCorrectOpen(true);
      },
      remove: (facts) => ask({ facts, ticked: false }),
      removeTicked: (facts) => ask({ facts, ticked: true }),
    },
    said,
    asks: {
      correcting,
      correctOpen,
      onCorrectClosed: () => setCorrectOpen(false),
      onCorrected: (fact) => {
        setRefused((held) => without(held, [fact]));
        say("correct", new Set([fact.id]));
      },
      removing,
      removeOpen,
      onRemoveClosed: (asked) => {
        setRefused((held) => without(held, asked.facts));
        setRemoveOpen(false);
      },
      onRemoveConfirmed: remove,
    },
  };
}

async function removeFact(companyId: string, fact: CompanyFact) {
  unwrap(
    await api.DELETE("/companies/{id}/facts/{factKey}", {
      params: {
        path: { id: companyId, factKey: `${fact.field}:${fact.value_key}` },
        ...ifMatch(requireVersion(fact.version)),
      },
    }),
  );
}

function without<Value>(
  held: ReadonlyMap<string, Value>,
  facts: readonly CompanyFact[],
): ReadonlyMap<string, Value> {
  const gone = new Set(facts.map((fact) => fact.id));
  return new Map([...held].filter(([id]) => !gone.has(id)));
}
