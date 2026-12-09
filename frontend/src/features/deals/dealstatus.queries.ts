// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { useSetAside } from "../../lib/setaside";

// The card's read, shared. Deal360 draws the briefing from it, and the email
// box takes `reply_to` out of the same entry. So the two cannot disagree on
// whether a message waits for an answer, and the box costs no second request.
//
// `live` is false for an archived deal, whose status the server refuses.
export function useDealStatusCard(dealId: string, live: boolean) {
  const t = useT();
  return useQuery({
    queryKey: ["deal-status", dealId],
    enabled: live,
    queryFn: async () => {
      return unwrap(
        await api.GET("/deals/{id}/status", {
          params: { path: { id: dealId }, query: { facts_only: true } },
        }),
        t,
      );
    },
  });
}

// The deal card's "Not now": set aside for this reader until the card names a
// different move, with the Undo every record page's move carries.
export function useDealMoveSetAside(dealId: string) {
  const t = useT();
  const client = useQueryClient();
  return useSetAside<string>({
    setAside: async (fingerprint) => {
      unwrap(
        await api.POST("/deals/{id}/move/dismiss", {
          params: { path: { id: dealId } },
          body: { fingerprint },
        }),
        t,
      );
    },
    restore: async (fingerprint) => {
      unwrap(
        await api.DELETE("/deals/{id}/move/dismiss", {
          params: { path: { id: dealId }, query: { fingerprint } },
        }),
        t,
      );
    },
    refresh: () =>
      client.invalidateQueries({ queryKey: ["deal-status", dealId] }),
    idOf: (fingerprint) => fingerprint,
  });
}
