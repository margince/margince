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
  const onSuccess = () => refreshAdvice(client);
  const away = useMutation({ mutationFn: putAside, onSuccess });
  // The row is off the page, so what refused the way back goes in a toast.
  const back = useMutation({
    mutationFn: bringBack,
    onSuccess,
    onError: (error) =>
      toast.show(problemMessageOf(error, t), { tone: "danger", sticky: true }),
  });
  // A set-aside that failed leaves its suggestion standing beside the task.
  const [added, setAdded] = useState<readonly SetAsideItem[]>([]);
  const drop = (item: SetAsideItem) =>
    setAdded((held) => held.filter((each) => each !== item));
  return {
    isAdded: (fingerprint: string) =>
      added.some((each) => each.fingerprint === fingerprint),
    failure: away.error,
    /** The two callbacks one press of "Add task" takes with it. */
    of: (fingerprint: string) => {
      const item = { companyId, fingerprint };
      return {
        onAdded: () => {
          setAdded((held) => [...held, item]);
          away.mutate(item, { onError: () => drop(item) });
        },
        onUndone: () => {
          drop(item);
          back.mutate(item);
        },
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
