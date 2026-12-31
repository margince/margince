// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the Filters and views library reads, and where its cut is held: one
// read of every saved view and one of every list, the caption under each row,
// and the search, pill and archived toggle in the address.

import { useEffect, useMemo, useState } from "react";
import {
  filterSentence,
  useSentenceWords,
} from "../../components/filtersentence";
import {
  mergeReferencedIds,
  referencedIdsOf,
} from "../../components/filtersentence.names";
import { SEARCH_DEBOUNCE_MS } from "../../design-system/debouncedsearch";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { type FilterResource, useFilterVocabulary } from "../../lib/filterdata";
import { type CoreLibraryType, LIBRARY_TYPES } from "../../lib/filtersaddress";
import { useLists } from "../../lib/lists.queries";
import { useAllSavedViews } from "../../lib/savedviews.queries";
import type { UrlParams } from "../../lib/urlstate";
import {
  type CutShortRead,
  cutShortNotes,
  type GroupRead,
  isCut,
  isFirstRun,
  type LibraryCut,
  type LibraryGroup,
  type LibraryItem,
  libraryItems,
  resourceOf,
  sortForReader,
  treeOf,
  visibleGroups,
  withFound,
} from "./library";

export const SEARCH_PARAM = "q";
export const TYPE_PARAM = "type";
export const ARCHIVED_PARAM = "archived";

/** The cut the address holds; an unknown type reads as no cut at all. */
export function cutOf(params: UrlParams): LibraryCut {
  const type = params.get(TYPE_PARAM);
  return {
    q: params.get(SEARCH_PARAM) ?? "",
    type: LIBRARY_TYPES.find((known) => known === type) ?? "all",
    archived: params.get(ARCHIVED_PARAM) === "1",
  };
}

export type LibraryReads = Readonly<{
  items: readonly LibraryItem[];
  settled: boolean;
  failed: boolean;
  viewsPending: boolean;
  viewsFailed: boolean;
  viewsError: unknown;
  listsPending: boolean;
  listsFailed: boolean;
  listsError: unknown;
  /** The list rows on screen answer the previous archived toggle, not this one. */
  listsHeld: boolean;
  /** A capped library's search the server has not answered: still paused, or out. */
  searchPending: boolean;
  readOf: (group: LibraryGroup) => GroupRead;
  truncated: boolean;
  viewsTruncated: boolean;
  listsTruncated: boolean;
  /** Every read answered in full, so a count is the whole figure. */
  countable: boolean;
  /** How many rows each read stopped at; 0 for a read that answered in full. */
  viewsLimit: number;
  listsLimit: number;
  retryViews: () => void;
  retryLists: () => void;
}>;

/**
 * One read of every saved view and one of every list, merged. While the lists
 * read is cut short, the search goes to the server too, once the reader pauses,
 * because the rows it would find may be past the cap; what it finds joins the
 * rows already held, which stay on screen before that answer lands and after.
 */
export function useLibraryReads(
  cut: LibraryCut,
  listsOn: boolean,
): LibraryReads {
  const { locale } = useLocale();
  const views = useAllSavedViews();
  const lists = useLists({ includeArchived: cut.archived }, listsOn, true);
  const listsTruncated = lists.data?.page.has_more === true;
  const search = useServerSearch(cut, listsOn && listsTruncated);
  const listRead = search.answer ?? lists;
  const viewRows = views.data?.views;
  const cappedRows = lists.data?.data;
  const listRows = listRead.data?.data;
  const items = useMemo(
    () =>
      sortForReader(
        libraryItems(
          viewRows ?? [],
          listsOn ? withFound(cappedRows ?? [], listRows ?? []) : [],
        ),
        locale,
      ),
    [viewRows, cappedRows, listRows, listsOn, locale],
  );
  const viewsPending = views.isPending;
  const viewsFailed = views.isError;
  const listsHeld = listsOn && lists.isPlaceholderData;
  // Held rows stand in for the answer; with none held, the read is still out.
  const listsPending =
    listsOn && (listRead.isPending || (listsHeld && cappedRows?.length === 0));
  const listsFailed = listsOn && listRead.isError;
  // Taken from the uncut reads: a search the server answered in full still
  // leaves the library itself past its cap, and a count over it would be short.
  const viewsTruncated = views.data?.truncated === true;
  const viewsCut = viewsTruncated ? (viewRows?.length ?? 0) : 0;
  const listsCut = listsTruncated ? (lists.data?.sent ?? 0) : 0;
  const settled = !viewsPending && !listsPending;
  const failed = viewsFailed || listsFailed;
  const truncated = viewsTruncated || listsTruncated;
  return {
    items,
    settled,
    failed,
    viewsPending,
    viewsFailed,
    viewsError: views.error,
    listsPending,
    listsFailed,
    listsError: listRead.error,
    listsHeld,
    searchPending: search.pending,
    readOf: (group) => {
      const withViews = group === "mine";
      if (listsPending || (withViews && viewsPending)) {
        return "pending";
      }
      return listsFailed || (withViews && viewsFailed) ? "failed" : "answered";
    },
    truncated,
    viewsTruncated,
    listsTruncated,
    countable: settled && !failed && !truncated && !listsHeld,
    viewsLimit: viewsCut,
    listsLimit: listsCut,
    retryViews: () => void views.refetch(),
    retryLists: () => void listRead.refetch(),
  };
}

/**
 * A capped library's search, sent once the reader pauses. It stays pending
 * until the server answers the words on screen, not an earlier search's.
 */
function useServerSearch(cut: LibraryCut, capped: boolean) {
  const typed = cut.q.trim();
  const q = usePaused(typed);
  const asked = capped && typed !== "";
  const searching = asked && q !== "";
  const searched = useLists(
    { q, includeArchived: cut.archived },
    searching,
    true,
  );
  return {
    answer: searching && !searched.isPending ? searched : undefined,
    pending:
      asked &&
      (q !== typed || searched.isPending || searched.isPlaceholderData),
  };
}

export type LibraryLayout = Readonly<{
  firstRun: boolean;
  narrowed: boolean;
  groups: readonly LibraryGroup[];
  /** The cut left no row, and every read that could hold one has answered. */
  cutEmpty: boolean;
  notesOf: (group: LibraryGroup | null) => CutShortRead[];
}>;

/** Which groups the page draws for the rows the cut leaves, and where each
 * cut-short read is said. */
export function libraryLayout(
  cut: LibraryCut,
  reads: LibraryReads,
  shown: readonly LibraryItem[],
  readerId: string | undefined,
  listsOn: boolean,
): LibraryLayout {
  const hasItems =
    !isFirstRun(reads.items) || (cut.archived && reads.items.length > 0);
  // A cut read is never a first run: a row past its cap may be one the library opens.
  const firstRun =
    reads.settled && !reads.failed && !reads.truncated && !hasItems;
  const narrowed = isCut(cut);
  const groups = firstRun
    ? []
    : visibleGroups(
        listsOn ? ["mine", "shared"] : ["mine"],
        shown,
        readerId,
        narrowed,
        reads.readOf,
      );
  // Nothing matched only once every read, a capped library's server search
  // included, has answered: until then the match may be out or refused.
  const cutEmpty =
    reads.settled &&
    !reads.failed &&
    narrowed &&
    hasItems &&
    shown.length === 0;
  const notesOf = cutShortNotes(groups, {
    views: reads.viewsTruncated,
    lists: reads.listsTruncated,
  });
  return { firstRun, narrowed, groups, cutEmpty, notesOf };
}

/** `value` once it has held still as long as the list search waits. */
export function usePaused(value: string): string {
  const [paused, setPaused] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setPaused(value), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [value]);
  return paused;
}

const SAVED_ON_LABEL: Record<CoreLibraryType, MessageKey> = {
  contacts: "filters.library.savedOn.contacts",
  companies: "filters.library.savedOn.companies",
  deals: "filters.library.savedOn.deals",
  leads: "filters.library.savedOn.leads",
  projects: "filters.library.savedOn.projects",
};

/**
 * What each row says under its name: a list's purpose, the list a view was
 * saved on, else the filter as a sentence. A vocabulary is read only for a
 * record type some row needs words for, and until it answers the filter is
 * counted rather than named.
 */
export function useCaptions(
  items: readonly LibraryItem[],
): (item: LibraryItem) => string {
  const t = useT();
  const wanted = new Set<FilterResource>(
    items
      .filter((item) => treeOf(item) !== null && !purposeOf(item))
      .map(resourceOf),
  );
  // Core types only. An extension's kind has no wording here, so its rows are
  // counted rather than named.
  const vocabularies: Readonly<
    Partial<Record<FilterResource, VocabularyRead>>
  > = {
    contact: useFilterVocabulary("contact", wanted.has("contact")),
    company: useFilterVocabulary("company", wanted.has("company")),
    deal: useFilterVocabulary("deal", wanted.has("deal")),
    lead: useFilterVocabulary("lead", wanted.has("lead")),
    project: useFilterVocabulary("project", wanted.has("project")),
  };
  const words = useSentenceWords(
    mergeReferencedIds(
      items.map((item) => {
        const tree = treeOf(item);
        return referencedIdsOf(
          tree ? [tree] : [],
          vocabularies[resourceOf(item)]?.data?.fields,
        );
      }),
    ),
  );
  return (item) => {
    if (item.kind === "listView") {
      return t(SAVED_ON_LABEL[item.type]);
    }
    const purpose = purposeOf(item);
    if (purpose) {
      return purpose;
    }
    const tree = treeOf(item);
    return tree
      ? filterSentence(
          tree,
          vocabularies[resourceOf(item)]?.data?.fields,
          words,
        )
      : "";
  };
}

type VocabularyRead = ReturnType<typeof useFilterVocabulary>;

function purposeOf(item: LibraryItem): string {
  return item.kind === "list" ? (item.list.purpose ?? "") : "";
}
