// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  type ReactNode,
  type RefObject,
  useEffect,
  useRef,
  useState,
} from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { focusDropped } from "../../design-system/focushandoff";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { factChecks, factFieldLabelKey } from "../../lib/factview";
import { problemMessageOf, unwrap } from "../../lib/problem";
import {
  type CompanyFact,
  type FactVerbActs,
  factWords,
} from "./companyfactparts";
import { factsKey, settleFacts } from "./companyfacts.query";
import { isTechnicalFact } from "./companytechnical";
import { CorrectClaimDialog, factClaim } from "./evidenceverdict";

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

type Asked = Readonly<{ facts: readonly CompanyFact[]; ticked: boolean }>;

const LEFT_LABELS = {
  confirm: "co.facts.confirmedLeft",
  correct: "co.facts.correctedLeft",
  remove: "co.facts.removedLeft",
} as const;

/**
 * Confirm, correct and remove for the facts of the chapter that holds `anchor`,
 * with the dialogs they ask in and the count left to check, in words.
 */
export function useFactActs({
  company,
  anchor,
}: Readonly<{ company: Company; anchor: RefObject<HTMLElement | null> }>): {
  acts: FactActs;
  said: string;
  dialogs: ReactNode;
} {
  const plural = usePlural();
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
    onSettled: (_failed, _error, sent) =>
      settleFacts(queryClient, sent.company),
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
    if (ticked && failed.size > 0) setFell({ act, count: failed.size });
    const done = new Set(
      facts.filter((fact) => !failed.has(fact.id)).map((fact) => fact.id),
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
    dialogs: (
      <>
        {correcting && (
          <CorrectClaimDialog
            open={correctOpen}
            company={holder}
            ruled={factClaim(company.id, correcting)}
            onClose={() => setCorrectOpen(false)}
            onCorrected={() => {
              setRefused((held) => without(held, [correcting]));
              say("correct", new Set([correcting.id]));
            }}
          />
        )}
        {removing && (
          <RemoveFactsDialog
            open={removeOpen}
            asked={removing}
            pending={removing.facts.some((fact) => busy.has(fact.id))}
            error={
              removing.ticked
                ? undefined
                : refused.get(removing.facts[0]?.id ?? "")
            }
            onClose={() => {
              setRefused((held) => without(held, removing.facts));
              setRemoveOpen(false);
            }}
            onConfirm={() => remove(removing)}
          />
        )}
      </>
    ),
  };
}

function RemoveFactsDialog({
  open,
  asked,
  pending,
  error,
  onClose,
  onConfirm,
}: Readonly<{
  open: boolean;
  asked: Asked;
  pending: boolean;
  error: unknown;
  onClose: () => void;
  onConfirm: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const count = asked.facts.length;
  const [first] = asked.facts;
  const several = count > 1;
  const words = { count: formatNumber(count, locale) };
  return (
    <ConfirmModal
      open={open}
      onClose={onClose}
      title={
        several
          ? plural("co.facts.removeManyTitle", count, words)
          : t("co.facts.removeTitle")
      }
      confirmLabel={
        several
          ? plural("co.facts.removeManyConfirm", count, words)
          : t("co.facts.removeConfirm")
      }
      confirmVariant="danger"
      pending={pending}
      error={error ? problemMessageOf(error, t) : undefined}
      onConfirm={onConfirm}
    >
      <p className="co-fact-ask">
        {several || !first
          ? t("co.facts.removeManyAsk")
          : t("co.facts.removeAsk", {
              field: t(factFieldLabelKey(first.field)),
              value: factWords(first, locale),
            })}
      </p>
    </ConfirmModal>
  );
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

/**
 * Where focus goes once an act has taken the control that held it. `arm` runs
 * at the press, while the acted fact still has neighbours to land on.
 */
function useFocusLanding(
  anchor: RefObject<HTMLElement | null>,
  working: boolean,
) {
  const landing = useRef<readonly string[]>(null);
  useEffect(() => {
    if (!landing.current || working) return;
    if (!focusDropped()) {
      const active = document.activeElement;
      // A panel or dialog that is still closing hands its focus back first.
      if (chapterOf(anchor.current)?.contains(active)) landing.current = null;
      return;
    }
    const ids = landing.current;
    landing.current = null;
    const target = ids
      .map((id) => factElement(anchor.current, id))
      .find((element) => element !== undefined);
    if (target) target.focus();
    else chapterOf(anchor.current)?.focus({ preventScroll: true });
  });
  return (facts: readonly CompanyFact[], fate: "stays" | "leaves") => {
    const acted = new Set(facts.map((fact) => fact.id));
    const drawn = [...drawnFacts(anchor.current)].map(
      (element) => element.dataset.fact ?? "",
    );
    const last = drawn.findLastIndex((id) => acted.has(id));
    const others = [
      ...drawn.slice(last + 1),
      ...drawn.slice(0, Math.max(last, 0)).reverse(),
    ].filter((id) => !acted.has(id));
    const self = facts.length === 1 && fate === "stays" ? [...acted] : [];
    landing.current = [...self, ...others];
  };
}

function chapterOf(anchor: HTMLElement | null) {
  return anchor?.closest<HTMLElement>(".chapter");
}

function drawnFacts(anchor: HTMLElement | null) {
  return chapterOf(anchor)?.querySelectorAll<HTMLElement>("[data-fact]") ?? [];
}

/** The part of a drawn fact that takes focus: its row, or its chip. */
export function factElement(
  anchor: HTMLElement | null,
  id: string,
): HTMLElement | undefined {
  const drawn = [...drawnFacts(anchor)].find(
    (element) => element.dataset.fact === id,
  );
  return drawn?.hasAttribute("tabindex")
    ? drawn
    : (drawn?.querySelector<HTMLElement>("button") ?? undefined);
}
