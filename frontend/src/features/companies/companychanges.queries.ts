// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  useInfiniteQuery,
  useMutation,
  useMutationState,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useUndoableRemoval } from "../../lib/undoableremoval";
import { accountScanKey } from "./accountscan";
import { useAddAsTask, useMayAddTaskTo } from "./addastask";
import type { Company } from "./companies";
import type { Change, Signal } from "./companychanges.fold";

type Status = Signal["status"];
type TaskLink = NonNullable<
  components["schemas"]["CreateTaskRequest"]["links"]
>[number];

const PAGE_LIMIT = 50;

const changesKey = (companyId: string) => ["signals", "company", companyId];

export function useCompanyChanges(companyId: string) {
  return useInfiniteQuery({
    queryKey: changesKey(companyId),
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/signals", {
          params: {
            query: {
              company_id: companyId,
              status: "open",
              limit: PAGE_LIMIT,
              ...(pageParam ? { cursor: pageParam } : {}),
            },
          },
        }),
      ),
    getNextPageParam: (last) => last.page.next_cursor ?? null,
  });
}

/** The signals one press moves, as they stood when it was made. */
type Mark = Readonly<{ signals: readonly Signal[]; status: Status }>;

/** The verbs on a change. One the reader may not use is absent. */
export type ChangeVerbs = Readonly<{
  dismiss?: (signals: readonly Signal[]) => void;
  addAsTask?: (change: Change) => void;
  isMarking: (signals: readonly Signal[]) => boolean;
  isAdding: (change: Change) => boolean;
  /** Its task was made here, so a second press would make another. */
  isAdded: (change: Change) => boolean;
}>;

export function useChangeVerbs(
  company: Pick<Company, "id" | "writable">,
  onOpenTask: (taskId: string) => void,
): ChangeVerbs {
  const mayMark = useCanWrite("signal", "update");
  const mayAdd = useMayAddTaskTo(company);
  const { id: companyId } = company;
  const { mark, reopen, isMarking } = useMarkSignals(companyId);
  const task = useAddAsTask();
  const [added, setAdded] = useState<ReadonlySet<string>>(new Set());

  const addAsTask = ({ signal, signals }: Change) => {
    let marked: ReturnType<typeof mark.mutateAsync> | undefined;
    task.add({
      itemId: signal.id,
      companyId,
      body: {
        subject: signal.summary,
        task_type: "review",
        links: linksOf(signal, companyId),
        source: "manual",
      },
      onOpen: onOpenTask,
      onAdded: () => {
        setAdded((held) => new Set(held).add(signal.id));
        if (mayMark)
          marked = mark.mutateAsync({ signals, status: "acknowledged" });
      },
      onUndone: () => {
        setAdded((held) => new Set([...held].filter((id) => id !== signal.id)));
        void marked?.then(({ moved }) => {
          if (moved.length > 0) reopen.mutate({ signals: moved });
        });
      },
    });
  };

  return {
    dismiss: mayMark
      ? (signals) => mark.mutate({ signals, status: "dismissed" })
      : undefined,
    addAsTask: mayAdd ? addAsTask : undefined,
    isMarking,
    isAdding: ({ signal }) => task.isAdding(signal.id),
    isAdded: ({ signal }) => added.has(signal.id),
  };
}

function useMarkSignals(companyId: string) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const client = useQueryClient();
  const toasts = useUndoableRemoval<readonly Signal[]>({
    removed: t("co.changes.dismissed"),
    restored: t("co.changes.restored"),
  });
  const mutationKey = ["mark-signals", companyId];
  const refuse = (message: string) =>
    toast.show(message, { tone: "danger", sticky: true });
  // Each write returns this, so the row waits until its own list has caught up.
  const refresh = () => {
    void client.invalidateQueries({ queryKey: ["company360", companyId] });
    void client.invalidateQueries({ queryKey: accountScanKey(companyId) });
    return client.invalidateQueries({ queryKey: changesKey(companyId) });
  };

  const reopen = useMutation({
    mutationKey,
    mutationFn: ({ signals }: Pick<Mark, "signals">) =>
      moveSignals({ signals, status: "open" }, t),
    onSuccess: ({ refusals }) => {
      if (refusals.length > 0) refuse(problemMessageOf(refusals[0], t));
      else toasts.restored.onSuccess();
      return refresh();
    },
  });

  const mark = useMutation({
    mutationKey,
    mutationFn: (press: Mark) => moveSignals(press, t),
    onSuccess: ({ moved, refusals }, { signals, status }) => {
      if (status === "dismissed" && moved.length > 0) {
        const partly =
          refusals.length > 0
            ? plural("co.changes.dismissPartly", refusals.length, {
                count: formatNumber(refusals.length, locale),
                total: formatNumber(signals.length, locale),
              })
            : undefined;
        toasts
          .removed((back) => reopen.mutate({ signals: back }), true, partly)
          .onSuccess(moved);
      } else if (refusals.length > 0) {
        const said =
          status === "acknowledged"
            ? t("co.changes.addedStillListed")
            : t("co.changes.dismissFailed");
        refuse(`${said} ${problemMessageOf(refusals[0], t)}`);
      }
      return refresh();
    },
  });

  const waiting = useMutationState({
    filters: { mutationKey, status: "pending" },
    select: ({ state }) => idsIn(state.variables),
  }).flat();
  return {
    mark,
    reopen,
    isMarking: (signals: readonly Signal[]) =>
      signals.some(({ id }) => waiting.includes(id)),
  };
}

// One refusal leaves the other signals moved, so every answer is kept.
async function moveSignals({ signals, status }: Mark, t: Translator) {
  const answers = await Promise.allSettled(
    signals.map(async ({ id, version }) =>
      unwrap(
        await api.PATCH("/signals/{id}", {
          params: { path: { id }, ...ifMatch(requireVersion(version)) },
          body: { status },
        }),
        t,
      ),
    ),
  );
  const moved: Signal[] = [];
  const refusals: unknown[] = [];
  for (const answer of answers) {
    if (answer.status === "fulfilled") moved.push(answer.value);
    else refusals.push(answer.reason);
  }
  return { moved, refusals };
}

function linksOf(signal: Signal, companyId: string): TaskLink[] {
  const company: TaskLink = { entity_type: "company", entity_id: companyId };
  const { entity_type, entity_id } = signal;
  return entity_type && entity_id && entity_id !== companyId
    ? [company, { entity_type, entity_id }]
    : [company];
}

function idsIn(variables: unknown): unknown[] {
  return typeof variables === "object" &&
    variables !== null &&
    "signals" in variables &&
    Array.isArray(variables.signals)
    ? variables.signals.map((signal: Signal) => signal.id)
    : [];
}
