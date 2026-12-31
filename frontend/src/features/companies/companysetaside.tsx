// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { ErrorLine } from "../../design-system/errorline";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useSetAside } from "../../lib/setaside";

/** One suggestion or moment, pinned to the company it was drawn on. */
type SetAsideItem = Readonly<{ companyId: string; fingerprint: string }>;

async function putAside({ companyId, fingerprint }: SetAsideItem) {
  unwrap(
    await api.POST("/companies/{id}/suggestions/dismiss", {
      params: { path: { id: companyId } },
      body: { fingerprint },
    }),
  );
}

async function bringBack({ companyId, fingerprint }: SetAsideItem) {
  unwrap(
    await api.DELETE("/companies/{id}/suggestions/dismiss", {
      params: { path: { id: companyId }, query: { fingerprint } },
    }),
  );
}

// The scan serves the merged list, so it re-reads with the 360. Otherwise a
// dismissed model finding would stand until the next open.
const refreshAdvice = (client: QueryClient) =>
  Promise.all([
    client.invalidateQueries({ queryKey: ["company360"] }),
    client.invalidateQueries({ queryKey: ["account-scan"] }),
  ]);

// A row goes when the re-read says so. Not hidden on click: that would hide it
// when the set-aside never reached the server.
export function useCompanySetAside(companyId: string) {
  const client = useQueryClient();
  const { deferOf, failure } = useSetAside<SetAsideItem>({
    setAside: putAside,
    restore: bringBack,
    refresh: () => refreshAdvice(client),
    idOf: ({ fingerprint }) => fingerprint,
  });
  return {
    deferOf: (fingerprint: string) => deferOf({ companyId, fingerprint }),
    failure,
  };
}

/**
 * The set-aside of a suggestion that became a task. It says nothing itself:
 * the toast of the added task carries the Undo for both.
 */
export function useAddedSetAside(companyId: string) {
  const t = useT();
  const toast = useToast();
  const client = useQueryClient();
  // Each added suggestion, with what refused its set-aside. A refused one still stands.
  const [added, setAdded] = useState<ReadonlyMap<string, Error | null>>(
    new Map(),
  );
  const note = (fingerprint: string, refusal: Error | null) =>
    setAdded((held) => new Map(held).set(fingerprint, refusal));
  const forget = (fingerprint: string) =>
    setAdded((held) => {
      const rest = new Map(held);
      rest.delete(fingerprint);
      return rest;
    });
  const onSuccess = () => void refreshAdvice(client);
  const away = useMutation({
    mutationFn: putAside,
    onSuccess,
    onError: (error, { fingerprint }) => note(fingerprint, error),
  });
  // The row is off the page, so what refused the way back goes in a toast.
  const back = useMutation({
    mutationFn: bringBack,
    onSuccess,
    onError: (error) =>
      toast.show(problemMessageOf(error, t), { tone: "danger", sticky: true }),
  });
  return {
    isAdded: (fingerprint: string) => added.get(fingerprint) === null,
    /** Why the first of these rows that failed to leave still stands. */
    failureAmong: (rows: readonly Readonly<{ fingerprint: string }>[]) =>
      rows
        .map(({ fingerprint }) => added.get(fingerprint))
        .find((refusal) => refusal instanceof Error) ?? null,
    /** The two callbacks one press of "Add task" takes with it. */
    of: (fingerprint: string) => {
      const item = { companyId, fingerprint };
      let left: Promise<boolean> | undefined;
      return {
        onAdded: () => {
          note(fingerprint, null);
          left = away.mutateAsync(item).then(
            () => true,
            () => false,
          );
        },
        // Sent before the set-aside has landed, the way back would lose to it.
        onUndone: () =>
          void left?.then((landed) => {
            forget(fingerprint);
            if (landed) back.mutate(item);
          }),
      };
    },
  };
}

export type DeferOf = ReturnType<typeof useCompanySetAside>["deferOf"];

// The row staying put with no word reads as a click that missed, and the rep
// clicks again.
export function DismissFailed({ failure }: Readonly<{ failure: Error }>) {
  const t = useT();
  return (
    <ErrorLine>
      {`${t("co.suggest.dismissFailed")} ${problemMessageOf(failure, t)}`}
    </ErrorLine>
  );
}
