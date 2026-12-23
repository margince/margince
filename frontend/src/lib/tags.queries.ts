// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { api } from "../api/client";
import type { components } from "../api/schema";
import { foldForMatch } from "../format/collate";
import { grants } from "./accessgrants";
import { ProblemError, unwrap } from "./problem";
import { RECORD_LIST_KEY } from "./recordlistkeys";
import { holdSeat, SeatChangedError, useMe } from "./session";
import type { MutationOutcome } from "./undoableremoval";

// The reads and writes behind the record page's tag panel.

export type RecordTag = components["schemas"]["RecordTag"];
export type Tag = components["schemas"]["Tag"];

/** The record types the tags panel serves. */
export type TaggableType = "contact" | "company" | "deal" | "lead";

/**
 * The panel, every list drawing this record's chips, and the tag page and its
 * counts all go stale together: each shows who carries the word.
 */
function invalidateTagged(
  queryClient: ReturnType<typeof useQueryClient>,
  entityType: TaggableType,
  entityID: string,
) {
  return Promise.all([
    queryClient.invalidateQueries({
      queryKey: ["record-tags", entityType, entityID],
    }),
    queryClient.invalidateQueries({
      queryKey: [RECORD_LIST_KEY[entityType]],
    }),
    queryClient.invalidateQueries({ queryKey: ["tag"] }),
    queryClient.invalidateQueries({ queryKey: ["tag-records"] }),
  ]);
}

/**
 * The tags on one record, and whether the vocabulary was withheld.
 *
 * `withheld` is NOT the same as an empty list, and the panel draws them
 * differently: a caller who may read the record but not the vocabulary is told
 * the words are hidden, because "no tags" is a claim about the record that
 * nobody established.
 */
export function useRecordTags(
  entityType: TaggableType,
  entityID: string,
  enabled = true,
) {
  return useQuery({
    enabled,
    queryKey: ["record-tags", entityType, entityID],
    queryFn: async () => {
      return unwrap(
        await api.GET("/records/{entity_type}/{entity_id}/tags", {
          params: { path: { entity_type: entityType, entity_id: entityID } },
        }),
      );
    },
    staleTime: 30_000,
  });
}

// Whether a record page's Tags row shows. It folds only while every read holds
// none, and once shown it stays, so removing the last tag keeps focus in place.
// A reader denied the vocabulary gets no tags from the page's own read. The row
// still shows for them, because it is where Margince says the tags are hidden.
export function useRecordCarriesTags(
  entityType: TaggableType,
  entityID: string,
  carried: readonly unknown[] | undefined,
): boolean {
  const read = useRecordTags(entityType, entityID, false).data;
  const session = useMe(false).data;
  const [shownFor, setShownFor] = useState<string | null>(null);
  const carries =
    read?.withheld === true ||
    (session !== undefined && !grants(session, "tag", "read")) ||
    (read?.data ?? []).length > 0 ||
    (carried ?? []).length > 0;
  if (carries && shownFor !== entityID) setShownFor(entityID);
  return carries || shownFor === entityID;
}

/**
 * The workspace's live tags, for the add-tag picker.
 *
 * Live only: the picker offers what can be applied, and a retired word cannot.
 * It stays on a record that already carries it, which is the panel's business
 * rather than this list's.
 */
export function useTagVocabulary(enabled = true) {
  return useQuery({ ...tagVocabularyQuery, enabled });
}

const tagVocabularyQuery = {
  queryKey: ["tags", "vocabulary"],
  // The catalog is capped and has no cursor, so a workspace past the cap gets
  // a CUT list. Carrying `has_more` through is what lets the picker say the
  // list is short — without it a word beyond the cap is indistinguishable
  // from a word that does not exist, and the reader coins a near-duplicate.
  queryFn: async (): Promise<{ tags: Tag[]; truncated: boolean }> => {
    const data = unwrap(await api.GET("/tags", {}));
    return { tags: data.data, truncated: data.page.has_more };
  },
  staleTime: 5 * 60_000,
};

async function applyTag(
  entityType: TaggableType,
  entityID: string,
  tagID: string,
) {
  unwrap(
    await api.POST("/tags/{id}/apply", {
      params: { path: { id: tagID } },
      body: { entity_type: entityType, entity_id: entityID },
    }),
  );
}

/**
 * Apply one existing tag to one record. `outcome` also hears an answer that
 * lands after the caller has unmounted, which a `mutate` call's own does not.
 */
export function useApplyTag(
  entityType: TaggableType,
  entityID: string,
  outcome: Partial<MutationOutcome<string>> = {},
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (tagID: string) => applyTag(entityType, entityID, tagID),
    onError: outcome.onError,
    onSuccess: (_, tagID) => {
      void invalidateTagged(queryClient, entityType, entityID);
      outcome.onSuccess?.(tagID);
    },
  });
}

export type RemovalUndo = components["schemas"]["RemovalUndo"];

/**
 * Take one tag off one record, leaving the tag itself alone. `onSuccess` gets
 * the handle that puts it back, or null when the record did not carry the tag.
 */
export function useRemoveTag(
  entityType: TaggableType,
  entityID: string,
  outcome: MutationOutcome<TagRestore | null>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (tagID: string): Promise<TagRestore | null> => {
      const data = unwrap(
        await api.DELETE("/tags/{id}/apply", {
          params: { path: { id: tagID } },
          body: { entity_type: entityType, entity_id: entityID },
        }),
      );
      return data ? { tagID, undo: data } : null;
    },
    onError: outcome.onError,
    onSuccess: async (restore) => {
      await invalidateTagged(queryClient, entityType, entityID);
      outcome.onSuccess(restore);
    },
  });
}

export type TagRestore = Readonly<{ tagID: string; undo: RemovalUndo }>;

/** Put back a tagging this reader removed, as it was assigned. */
export function useRestoreTag(
  entityType: TaggableType,
  entityID: string,
  outcome: MutationOutcome<TagRestore>,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (input: TagRestore) => {
      unwrap(
        await api.POST("/tags/{id}/apply/restore", {
          params: { path: { id: input.tagID } },
          body: input.undo,
        }),
      );
    },
    onError: outcome.onError,
    onSuccess: async (_, input) => {
      await invalidateTagged(queryClient, entityType, entityID);
      outcome.onSuccess(input);
    },
  });
}

/**
 * Every write to the vocabulary refreshes the same three reads.
 *
 * The catalog is what the Tags card draws. The vocabulary is what the pickers and
 * the filter dials offer, and a word coined here has to reach them or an admin
 * adds a tag and then cannot find it. The record reads carry the words
 * themselves, so a rename that did not reach them would leave the old spelling
 * on every open record page.
 */
export function useTagVocabularyInvalidation() {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: ["tags"] });
    void queryClient.invalidateQueries({ queryKey: ["tag"] });
    void queryClient.invalidateQueries({ queryKey: ["record-tags"] });
    // The three record LISTS carry their rows' tags inline, keyed under their
    // own prefixes rather than under any tag key. Without these a rename or a
    // merge leaves the old spelling on every row a reader has already loaded,
    // for as long as that page stays fresh — and this client disables refetch
    // on focus, so coming back to the tab does not repair it.
    for (const list of TAGGED_LISTS) {
      void queryClient.invalidateQueries({ queryKey: [list] });
    }
  };
}

/** The list reads whose rows carry tags inline. */
const TAGGED_LISTS = ["contacts", "companies", "deals"] as const;

export function useCreateTag() {
  const invalidate = useTagVocabularyInvalidation();
  return useMutation({
    mutationFn: async (body: components["schemas"]["CreateTagRequest"]) => {
      return unwrap(await api.POST("/tags", { body }));
    },
    onSuccess: invalidate,
  });
}

/** One spelling of "the same tag name" for a lookup after a conflict. */
function sameTagName(a: string, b: string) {
  return foldForMatch(a.trim()) === foldForMatch(b.trim());
}

/**
 * Create a tag, or find it when the workspace already has the name.
 *
 * The picker offers "Create" from a cached list, which can be older than a
 * word a colleague just added. The server then answers 409. The list is
 * fetched again and the existing tag is returned, so the reader still gets the
 * tag they asked for rather than a refusal.
 */
async function createOrFindTag(
  queryClient: ReturnType<typeof useQueryClient>,
  name: string,
): Promise<Tag> {
  const created = await api.POST("/tags", { body: { name } });
  if (created.response.status !== 409) {
    return unwrap(created);
  }
  await queryClient.invalidateQueries({
    queryKey: tagVocabularyQuery.queryKey,
  });
  const vocabulary = await queryClient.fetchQuery(tagVocabularyQuery);
  const existing = vocabulary.tags.find((tag) => sameTagName(tag.name, name));
  return existing ?? unwrap(created);
}

export function useCreateOrFindTag() {
  const queryClient = useQueryClient();
  const invalidate = useTagVocabularyInvalidation();
  return useMutation({
    mutationFn: (name: string) => createOrFindTag(queryClient, name),
    onSuccess: invalidate,
  });
}

/**
 * The tag exists and the record does not carry it: only the apply was refused.
 * It carries that refusal's problem, so a reader of its code still finds one.
 */
export class TagNotAppliedError extends ProblemError {
  readonly tagName: string;
  constructor(tagName: string, cause: unknown) {
    super(cause instanceof ProblemError ? cause.problem : null);
    this.name = "TagNotAppliedError";
    this.tagName = tagName;
    this.cause = cause;
  }
}

/**
 * Create a tag, or find it, and put it on one record. One mutation, so the
 * apply still follows when the picker unmounts while the create is out. It does
 * not once the reader has signed out, and then `onError` has no one to tell.
 */
export function useCreateAndApplyTag(
  entityType: TaggableType,
  entityID: string,
  onError: (error: Error) => void,
) {
  const queryClient = useQueryClient();
  const invalidateVocabulary = useTagVocabularyInvalidation();
  return useMutation({
    mutationFn: async (name: string): Promise<Tag> => {
      const checkSeat = holdSeat(queryClient);
      const tag = await createOrFindTag(queryClient, name);
      // Before the apply: the tag is in the vocabulary even when that is refused.
      invalidateVocabulary();
      try {
        await checkSeat();
        await applyTag(entityType, entityID, tag.id);
      } catch (error) {
        if (error instanceof SeatChangedError) throw error;
        throw new TagNotAppliedError(tag.name, error);
      }
      return tag;
    },
    onError: (error) => {
      if (!(error instanceof SeatChangedError)) onError(error);
    },
    onSuccess: () => {
      void invalidateTagged(queryClient, entityType, entityID);
    },
  });
}
