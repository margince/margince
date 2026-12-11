// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The list surface's reads and writes over /lists, in one place so every
// screen that shows a list — the library, the list page, a record's "Add to
// Shortlist" — reads the same cache entries and invalidates them the same way.

import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { recordListsKey } from "./activitykeys";
import { LISTS_KEY } from "./listkeys";
import { throwProblem, unwrap } from "./problem";
import { useMe } from "./session";
import type { MutationOutcome } from "./undoableremoval";

/** The core record types the list screens draw. */
export type ListRecordType =
  | "contact"
  | "company"
  | "deal"
  | "lead"
  | "project";
type WireList = components["schemas"]["List"];
export type List = Omit<WireList, "entity_type"> & {
  entity_type: ListRecordType;
};

const CORE_LIST_TYPES: readonly string[] = [
  "contact",
  "company",
  "deal",
  "lead",
  "project",
] satisfies readonly ListRecordType[];

export function isCoreListType(type: string): type is ListRecordType {
  return CORE_LIST_TYPES.includes(type);
}

/**
 * A list as the list screens draw it. A list over an extension kind has no
 * member screen. Reads of many leave it out, and a read of one refuses it.
 */
function coreList(list: WireList): List {
  if (!isCoreListType(list.entity_type)) {
    throw new Error(`no screen draws a list of ${list.entity_type}`);
  }
  return { ...list, entity_type: list.entity_type };
}
export type ListHistoryEntry = components["schemas"]["ListHistoryEntry"];
export type ListExplanation = components["schemas"]["ListMemberExplanation"];
export type ListLinkedValue = components["schemas"]["ListLinkedValue"];
export type ListClauseVerdict = components["schemas"]["ListClauseVerdict"];
export type ListVisit = components["schemas"]["ListVisit"];
export type ListMember = components["schemas"]["ListMember"];

/**
 * Whether this installation has lists switched on. The server answers 404 on
 * every list route while it has not, so a surface that offered one would only
 * lead to a refusal; an unreadable /me fails closed the same way.
 */
export function useListsAvailable(): boolean {
  return useMe().data?.settings_availability?.lists === true;
}

export type ListQuery = Readonly<{
  entityType?: ListRecordType;
  listType?: List["list_type"];
  q?: string;
  /** Archived lists too; absent is the live ones alone. */
  includeArchived?: boolean;
}>;

/**
 * The lists a query names. `keepRows` holds the rows already read on screen
 * while a changed query is answered, for a caller that re-asks under the reader.
 */
export function useLists(query: ListQuery, enabled = true, keepRows = false) {
  return useQuery({
    queryKey: [LISTS_KEY, "all", query],
    enabled,
    placeholderData: keepRows ? keepPreviousData : undefined,
    queryFn: async () => {
      const page = unwrap(
        await api.GET("/lists", {
          params: {
            query: {
              entity_type: query.entityType,
              list_type: query.listType,
              q: query.q || undefined,
              include_archived: query.includeArchived || undefined,
            },
          },
        }),
      );
      return {
        ...page,
        data: page.data
          .filter((list) => isCoreListType(list.entity_type))
          .map(coreList),
        /** Rows the server sent, before those of a kind no core screen reads. */
        sent: page.data.length,
      };
    },
  });
}

export function useList(id: string, enabled = true) {
  return useQuery({
    enabled,
    queryKey: [LISTS_KEY, "one", id],
    queryFn: async () => {
      return coreList(
        unwrap(
          await api.GET("/lists/{id}", {
            params: { path: { id } },
          }),
        ),
      );
    },
  });
}

export function useListHistory(id: string) {
  return useQuery({
    queryKey: [LISTS_KEY, "history", id],
    queryFn: async () => {
      return unwrap(
        await api.GET("/lists/{id}/history", {
          params: { path: { id }, query: { limit: 50 } },
        }),
      );
    },
  });
}

/**
 * Records that the reader opened a list. The server keeps counting from the
 * visit before this one while it is in progress, so the list and the library
 * are read again and still say what was new.
 */
export function useVisitList() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (id: string): Promise<ListVisit> => {
      return unwrap(
        await api.POST("/lists/{id}/visit", {
          params: { path: { id } },
        }),
      );
    },
    onSuccess: (_visit, id) =>
      Promise.all([
        client.invalidateQueries({ queryKey: [LISTS_KEY, "all"] }),
        client.invalidateQueries({ queryKey: [LISTS_KEY, "one", id] }),
      ]),
  });
}

/**
 * Why one record is or is not on a list. Kept under the record's own lists
 * key, so a write to the record makes an open verdict stale with them.
 */
export function useExplanation(
  listId: string,
  recordType: ListedRecordType,
  recordId: string,
) {
  return useQuery({
    queryKey: [...recordListsKey(recordType, recordId), "why", listId],
    queryFn: async () => {
      return unwrap(
        await api.GET("/lists/{id}/members/{recordId}/why", {
          params: { path: { id: listId, recordId } },
        }),
      );
    },
  });
}

/**
 * What the list says about each of these records: a Live List member's filter
 * values, a Shortlist member's chooser, date and note. A record that is not a
 * member, or that the reader cannot see, is absent.
 */
export async function listMembersAmong(
  listId: string,
  recordIds: readonly string[],
  signal?: AbortSignal,
): Promise<ReadonlyMap<string, ListMember>> {
  if (recordIds.length === 0) {
    return new Map();
  }
  // One failed chunk stops its siblings; the caller's abort stops them all.
  const stop = new AbortController();
  const chunkSignal = signal
    ? AbortSignal.any([signal, stop.signal])
    : stop.signal;
  const reads: Promise<readonly ListMember[]>[] = [];
  for (let at = 0; at < recordIds.length; at += MEMBER_IDS_PER_READ) {
    reads.push(
      readMembersAmong(
        listId,
        recordIds.slice(at, at + MEMBER_IDS_PER_READ),
        chunkSignal,
      ),
    );
  }
  try {
    const members = (await Promise.all(reads)).flat();
    return new Map(members.map((member) => [member.entity_id, member]));
  } catch (error) {
    stop.abort();
    throw error;
  }
}

// Ids ride the query string, and a proxy's default request-line limit is 8 KB.
const MEMBER_IDS_PER_READ = 100;

async function readMembersAmong(
  listId: string,
  recordIds: readonly string[],
  signal: AbortSignal,
): Promise<readonly ListMember[]> {
  const data = unwrap(
    await api.GET("/lists/{id}/members", {
      params: { path: { id: listId }, query: { entity_id: [...recordIds] } },
      signal,
    }),
  );
  return data.data;
}

/** The record types a record page offers lists on. */
export type ListedRecordType = Exclude<ListRecordType, "project">;

/** The lists one record is on that the reader may find. */
export function useRecordLists(entityType: ListedRecordType, recordId: string) {
  return useQuery({
    queryKey: recordListsKey(entityType, recordId),
    queryFn: async () => {
      const found = unwrap(
        await api.GET("/records/{entity_type}/{entity_id}/lists", {
          params: { path: { entity_type: entityType, entity_id: recordId } },
        }),
      );
      return {
        ...found,
        data: found.data
          .filter((list) => isCoreListType(list.entity_type))
          .map(coreList),
      };
    },
  });
}

/** Every list read goes stale together: a change to one list can move a
 * count, a member page, a why and the library row that shows it. */
function useInvalidateLists() {
  const client = useQueryClient();
  return () =>
    Promise.all([
      client.invalidateQueries({ queryKey: [LISTS_KEY] }),
      client.invalidateQueries({ queryKey: ["company360"] }),
    ]);
}

export type NewList = Readonly<{
  name: string;
  entityType: ListRecordType;
  listType: List["list_type"];
  definition?: Record<string, unknown>;
  purpose?: string;
  sharing: List["sharing"];
  /** Only with team sharing; null or absent is the owner's teams. */
  teamId?: string | null;
}>;

export function useCreateList() {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (input: NewList) => {
      return unwrap(
        await api.POST("/lists", {
          body: {
            name: input.name,
            entity_type: input.entityType,
            list_type: input.listType,
            definition: input.definition,
            purpose: input.purpose || undefined,
            sharing: input.sharing,
            team_id: input.teamId ?? undefined,
          },
        }),
      );
    },
    onSuccess: invalidate,
  });
}

export type ListEdit = Readonly<{
  id: string;
  version: number;
  name?: string;
  purpose?: string | null;
  sharing?: List["sharing"];
  /** Absent leaves the team as it is; null moves it to the owner's teams. */
  teamId?: string | null;
  stewardId?: string;
  /** A Live List's new filter tree, in the stored encoding. */
  definition?: Record<string, unknown>;
}>;

export function useUpdateList() {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (edit: ListEdit) => {
      return unwrap(
        await api.PATCH("/lists/{id}", {
          params: { path: { id: edit.id } },
          body: {
            version: edit.version,
            name: edit.name,
            purpose: edit.purpose,
            sharing: edit.sharing,
            team_id: edit.teamId,
            steward_id: edit.stewardId,
            definition: edit.definition,
          },
        }),
      );
    },
    onSuccess: invalidate,
  });
}

export function useArchiveList() {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (input: Readonly<{ id: string; archive: boolean }>) => {
      const { data, error } = input.archive
        ? await api.DELETE("/lists/{id}", {
            params: { path: { id: input.id } },
          })
        : await api.POST("/lists/{id}/restore", {
            params: { path: { id: input.id } },
          });
      if (error) {
        throwProblem(error);
      }
      return data;
    },
    onSuccess: invalidate,
  });
}

export type MemberChange = Readonly<{
  listId: string;
  entityType: ListRecordType;
  entityId: string;
  note?: string;
}>;

export function useChangeMember() {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (input: MemberChange) => {
      unwrap(
        await api.POST("/lists/{id}/members", {
          params: { path: { id: input.listId } },
          body: {
            entity_type: input.entityType,
            entity_id: input.entityId,
            note: input.note || undefined,
          },
        }),
      );
    },
    onSuccess: invalidate,
  });
}

export type MemberRestore = Readonly<{
  listId: string;
  undo: components["schemas"]["RemovalUndo"];
}>;

/**
 * Take one record off a Shortlist. `onSuccess` gets the handle that puts it
 * back, or null from a server that answered without one.
 */
export function useRemoveMember(
  outcome: MutationOutcome<MemberRestore | null>,
) {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (input: MemberChange): Promise<MemberRestore | null> => {
      const data = unwrap(
        await api.POST("/lists/{id}/members/remove", {
          params: { path: { id: input.listId } },
          body: { entity_type: input.entityType, entity_id: input.entityId },
        }),
      );
      return data ? { listId: input.listId, undo: data } : null;
    },
    onError: outcome.onError,
    onSuccess: async (restore) => {
      await invalidate();
      outcome.onSuccess(restore);
    },
  });
}

/** Put back a record this reader took off a Shortlist, as its author left it. */
export function useRestoreMember(outcome: MutationOutcome<MemberRestore>) {
  const invalidate = useInvalidateLists();
  return useMutation({
    mutationFn: async (input: MemberRestore) => {
      unwrap(
        await api.POST("/lists/{id}/members/restore", {
          params: { path: { id: input.listId } },
          body: input.undo,
        }),
      );
    },
    onError: outcome.onError,
    onSuccess: async (_, input) => {
      await invalidate();
      outcome.onSuccess(input);
    },
  });
}
