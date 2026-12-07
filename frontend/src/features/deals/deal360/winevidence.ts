// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import type { MessageKey } from "../../../i18n/en";
import { unwrap } from "../../../lib/problem";

export type WinGap = NonNullable<
  components["schemas"]["DealWinEvidence"]["missing"]
>;

// One line per thing the signed agreement can still lack. Keyed on the
// server's own enum, so a code added there fails the build here.
export const WIN_GAP_COPY: Readonly<Record<WinGap, MessageKey>> = {
  no_contract: "deals.winMissingNoContract",
  contract_draft: "deals.winMissingContractDraft",
  contract_unsigned: "deals.winMissingContractUnsigned",
  no_paper: "deals.winMissingNoPaper",
  paper_not_contract: "deals.winMissingPaperNotContract",
};

/** The gap a refusal or an evidence read named, or undefined for a code this client does not know. */
export function winGapOf(code: string | undefined): WinGap | undefined {
  return (Object.keys(WIN_GAP_COPY) as WinGap[]).find((gap) => gap === code);
}

/**
 * Whether the deal has the signed agreement a win rests on, asked while the
 * dialog that closes it as won is open.
 *
 * Never kept, because a cached answer from before an agreement was archived
 * would let the reader through to a refusal. The server asks again when the
 * win lands. A failed read leaves the data empty, and the dialog then asks
 * only if the server refuses.
 */
function useDealWinEvidence(dealId: string | null, asked: boolean) {
  return useQuery({
    queryKey: ["deals", dealId, "win-evidence"],
    enabled: asked && dealId !== null,
    gcTime: 0,
    staleTime: 0,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/deals/{id}/win-evidence", {
          params: { path: { id: dealId ?? "" } },
        }),
      ),
  });
}

type AskedAdvance = Readonly<{
  dealId: string;
  toStage: Readonly<{ semantic: string }>;
}>;

/**
 * What the win dialog asks about contract evidence, for the advance it was
 * opened on.
 *
 * `needed` means ask how the win happened: the read found no signed contract,
 * or the server refused this deal's win. `checking` holds Confirm while the
 * read is out, except during the press. The press asks again through
 * `stillBare`, because the server takes a stated reason without looking.
 */
export function useWinQuestion(
  pending: AskedAdvance | null,
  refusedDealId: string | null,
  refusedGap: WinGap | undefined,
  submitting: boolean,
) {
  const asked = pending?.toStage.semantic === "won";
  const evidence = useDealWinEvidence(pending?.dealId ?? null, asked);
  const refused = pending !== null && refusedDealId === pending.dealId;
  return {
    needed: asked && (evidence.data?.has_signed_contract === false || refused),
    // What the refusal named outranks the read made when the dialog opened:
    // the server judged the evidence as it stood at the press.
    missing: refused ? refusedGap : winGapOf(evidence.data?.missing),
    checking: asked && evidence.isFetching && !submitting,
    stillBare: async (dealId: string) =>
      refusedDealId === dealId ||
      (await evidence.refetch()).data?.has_signed_contract !== true,
  };
}
