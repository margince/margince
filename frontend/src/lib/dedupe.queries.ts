// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryClient,
  type QueryKey,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../api/client";
import { fileListKeys } from "./attachmentkeys";
import { problemCodeOf, problemStatus, unwrap } from "./problem";
import { invalidateRecord, invalidateRetiredRecord } from "./recordwritekeys";
import {
  companyPairsKey,
  contactCasesKey,
  dsrsKey,
  worklistKey,
} from "./workkeys";

export type PairDisposition = "merge" | "not_a_duplicate";

// A decided or re-opened pair re-shapes the Worklist rows and every contact
// case read off the pairs, so both reads go stale together.
function invalidatePairReads(client: QueryClient): Promise<unknown> {
  return Promise.all([
    client.invalidateQueries({ queryKey: worklistKey }),
    client.invalidateQueries({ queryKey: contactCasesKey }),
    client.invalidateQueries({ queryKey: companyPairsKey }),
  ]);
}

/**
 * The reads a contact merge reshapes: each named contact's own pages, the
 * contact lists that showed the merged-away record, and the pair reads. The
 * subject requests that named it go stale too. The case merge and a merge of
 * one contact pair both end here.
 */
export function invalidateAfterContactMerge(
  client: QueryClient,
  contactIds: Iterable<string>,
  survivorId: string | undefined,
): Promise<unknown> {
  const ids = [...new Set(contactIds)];
  return Promise.all([
    invalidatePairReads(client),
    client.invalidateQueries({ queryKey: ["contacts"] }),
    client.invalidateQueries({ queryKey: dsrsKey }),
    ...ids.map((id) =>
      id === survivorId
        ? invalidateRecord(client, "contact", id)
        : invalidateRetiredRecord(client, "contact", id),
    ),
    // The merged-away contact's files and message links move to the survivor.
    ...movedFileKeys("contact", ids).map((queryKey) =>
      client.invalidateQueries({ queryKey }),
    ),
  ]);
}

// A merge refiles every file of the merged-away record under the survivor.
function movedFileKeys(
  kind: "contact" | "company",
  ids: readonly string[],
): QueryKey[] {
  return ids.flatMap((id) =>
    fileListKeys({ entityType: kind, entityId: id }, "moved"),
  );
}

/**
 * Deciding one pair: merge into a surviving record, or say they are not the
 * same and never be asked again.
 *
 * One writer for both answers, because the server has one. `merge` runs the
 * owning module's own merge server-side. A client calling the merge endpoint
 * directly would be a second way to do the same thing with a different audit
 * trail.
 *
 * `winner_id` is REQUIRED for `merge` and refused for the other answer. The
 * caller passes it only with a merge, and an absent one serialises away.
 */
export function useDedupeDisposition() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      id: string;
      disposition: PairDisposition;
      winnerId?: string;
      /** Both ends of a contact pair, so a merge stales their pages too. */
      contactIds?: readonly string[];
      /** Both ends of a company pair, whose libraries a merge combines. */
      companyIds?: readonly string[];
    }) => {
      unwrap(
        await api.POST("/dedupe/candidates/{id}/disposition", {
          params: { path: { id: input.id } },
          body: { disposition: input.disposition, winner_id: input.winnerId },
        }),
      );
    },
    onSuccess: (_, input) => {
      if (input.disposition !== "merge")
        return invalidatePairReads(queryClient);
      if (input.contactIds) {
        return invalidateAfterContactMerge(
          queryClient,
          input.contactIds,
          input.winnerId,
        );
      }
      return Promise.all([
        invalidatePairReads(queryClient),
        ...movedFileKeys("company", input.companyIds ?? []).map((queryKey) =>
          queryClient.invalidateQueries({ queryKey }),
        ),
      ]);
    },
  });
}

/** Saying "not the same" to several pairs at once; the server dismisses all or none. */
export function useDedupeDismissals() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { ids: readonly string[] }) => {
      unwrap(
        await api.POST("/dedupe/candidates/dismissals", {
          body: { candidate_ids: [...input.ids] },
        }),
      );
    },
    onSuccess: () => invalidatePairReads(queryClient),
  });
}

/** Re-opening a dismissed pair, so it is asked about again. */
export function useDedupeUndo() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: { id: string }) => {
      unwrap(
        await api.POST("/dedupe/candidates/{id}/undo", {
          params: { path: { id: input.id } },
        }),
      );
    },
    onSuccess: () => invalidatePairReads(queryClient),
  });
}

/**
 * Why a pair decision or undo failed, as the three outcomes a reader acts on.
 * A refusal refuses again however often it is pressed, so the reader needs
 * someone with more authority. A settled pair was decided first by someone
 * else, so the reader needs a fresh read. Only `failed` is worth a retry.
 */
export type PairDecisionFailure = "refused" | "settled" | "failed";

export function pairDecisionFailure(error: unknown): PairDecisionFailure {
  const code = problemCodeOf(error);
  if (code === "permission_denied" || problemStatus(error) === 403) {
    return "refused";
  }
  if (code === "already_disposed" || code === "not_undoable") return "settled";
  return "failed";
}

/** The ids of the other companies an open pair puts beside this one, every page of them. */
export async function readCompanyPairs(companyId: string): Promise<string[]> {
  const others: string[] = [];
  let cursor: string | undefined;
  do {
    const page = unwrap(
      await api.GET("/dedupe/candidates", {
        params: {
          query: {
            status: "open",
            entity_type: "company",
            record_id: companyId,
            limit: 100,
            cursor,
          },
        },
      }),
    );
    for (const pair of page.data) {
      others.push(pair.left_id === companyId ? pair.right_id : pair.left_id);
    }
    cursor = page.page.has_more
      ? (page.page.next_cursor ?? undefined)
      : undefined;
  } while (cursor !== undefined);
  return others;
}

export function useCompanyPairs(companyId: string) {
  return useQuery({
    queryKey: [...companyPairsKey, companyId],
    queryFn: () => readCompanyPairs(companyId),
  });
}
