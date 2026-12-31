// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Filters and views library as data. Pure, so the rules the page draws by
// are proved here without a page.

import { listOpening } from "../../components/listquery.options";
import { arrivalParams } from "../../components/listqueryparams";
import {
  type SavedListState,
  viewOpening,
} from "../../components/savedviews.state";
import {
  forReader,
  holdsEveryWord,
  searchWords,
  stable,
} from "../../format/collate";
import type { Locale } from "../../i18n";
import { VIEW_PARAM } from "../../lib/deals.queries";
import { isExtensionEntityKind } from "../../lib/entity";
import type { FilterResource } from "../../lib/filterdata";
import {
  type CoreLibraryType,
  type LibraryType,
  libraryTypeOfList,
  type ObjectTab,
  resourceOf as resourceOfTab,
  viewPageHref,
} from "../../lib/filtersaddress";
import type { List } from "../../lib/lists.queries";
import { routeHash } from "../../lib/router";
import type { SavedView } from "../../lib/savedviews.queries";
import { decode, type Node } from "../../lib/segmentpredicate";
import { hashWithParams } from "../../lib/urlstate";

/** A view saved on a list screen, which opens on that list. */
export type ListViewItem = Readonly<{
  kind: "listView";
  view: SavedView;
  state: SavedListState;
  type: CoreLibraryType;
}>;

export type LibraryItem =
  | Readonly<{ kind: "view"; view: SavedView; tree: Node; tab: ObjectTab }>
  | ListViewItem
  | Readonly<{ kind: "list"; list: List }>;

/** `mine`: what the reader owns. `shared`: what someone else or nobody owns. */
export type LibraryGroup = "mine" | "shared";

/** The cut the address holds: the search, the pressed pill, the archived toggle. */
export type LibraryCut = Readonly<{
  q: string;
  type: CoreLibraryType | "all";
  archived: boolean;
}>;

/**
 * Saved views and lists as one set of rows. A view opens where `viewOpening`
 * says. One that opens nowhere is left out: a row that opens onto nothing is
 * worse than no row.
 */
export function libraryItems(
  views: readonly SavedView[],
  lists: readonly List[],
): LibraryItem[] {
  const fromViews = views.flatMap((view): LibraryItem[] => {
    const opens = viewOpening(view);
    if (opens?.kind === "builder") {
      return [{ kind: "view", view, tree: opens.tree, tab: opens.tab }];
    }
    return opens?.kind === "list"
      ? [{ kind: "listView", view, state: opens.state, type: opens.type }]
      : [];
  });
  const fromLists = lists.map((list): LibraryItem => ({ kind: "list", list }));
  return [...fromViews, ...fromLists];
}

/**
 * A capped read's lists, and what a server search found past the cap. The
 * server never matches a caption, so a held row it missed may still be wanted.
 */
export function withFound(
  capped: readonly List[],
  found: readonly List[],
): List[] {
  const held = new Set(capped.map((list) => list.id));
  return [...capped, ...found.filter((list) => !held.has(list.id))];
}

export function nameOf(item: LibraryItem): string {
  return item.kind === "list" ? item.list.name : item.view.name;
}

/** Unique across both kinds, since a view and a list may share an id. */
export function keyOf(item: LibraryItem): string {
  return item.kind === "list" ? `l:${item.list.id}` : `v:${item.view.id}`;
}

export function typeOf(item: LibraryItem): LibraryType {
  switch (item.kind) {
    case "view":
      return item.tab;
    case "listView":
      return item.type;
    case "list":
      return libraryTypeOfList(item.list.entity_type);
  }
}

/** The record type whose vocabulary names this row's fields. */
export function resourceOf(item: LibraryItem): FilterResource {
  switch (item.kind) {
    case "view":
      return resourceOfTab(item.tab);
    case "listView":
      return item.type === "projects" ? "project" : resourceOfTab(item.type);
    case "list":
      return item.list.entity_type;
  }
}

/** The filter a row selects by, or null for a Shortlist, a list's view or an unreadable one. */
export function treeOf(item: LibraryItem): Node | null {
  switch (item.kind) {
    case "view":
      return item.tree;
    case "listView":
      return null;
    case "list":
      return item.list.list_type === "dynamic"
        ? decode(item.list.definition)
        : null;
  }
}

/**
 * Where a row opens. `leadsOpening` is what the leads queue opens on for this
 * reader; while it is unknown, a view saved on that queue opens nowhere yet.
 */
export function hrefOf(
  item: LibraryItem,
  leadsOpening: Readonly<Record<string, string>> | undefined,
): string | undefined {
  switch (item.kind) {
    case "view":
      return viewPageHref(item.tab, item.view.id);
    case "listView":
      if (item.type !== "leads") {
        return listViewHref(item, {});
      }
      return leadsOpening && listViewHref(item, leadsOpening);
    case "list":
      return routeHash({ screen: "lists", id: item.list.id });
  }
}

/**
 * Where a view saved on a list opens: that list, with the view's dials in an
 * address the list reads as the reader's choice. `openingFilters` are the
 * filters that list opens on for this reader.
 */
export function listViewHref(
  item: ListViewItem,
  openingFilters: Readonly<Record<string, string>>,
): string {
  const opening = listOpening(undefined, openingFilters);
  const dials = new Map(
    arrivalParams(
      { ...item.state, perPage: item.state.perPage ?? opening.perPage },
      opening,
    ),
  );
  if (item.type === "deals") {
    // Deals saves a view from its table alone, so the view opens there.
    dials.set(VIEW_PARAM, "table");
  }
  return hashWithParams(routeHash({ screen: item.type }), dials);
}

export function isArchived(item: LibraryItem): boolean {
  return item.kind === "list" && Boolean(item.list.archived_at);
}

export function ownedByReader(
  list: Pick<List, "owner_id">,
  readerId: string | undefined,
): boolean {
  // Not a bare `===`: an ownerless list would match an unknown reader.
  return readerId !== undefined && list.owner_id === readerId;
}

/**
 * A saved view is private in V1, so it is always the reader's own. A list
 * goes by its owner, not its audience, so a list the reader shares stays theirs.
 */
export function groupOf(
  item: LibraryItem,
  readerId: string | undefined,
): LibraryGroup {
  if (item.kind !== "list") {
    return "mine";
  }
  return ownedByReader(item.list, readerId) ? "mine" : "shared";
}

export function listsLanding(
  shown: readonly LibraryItem[],
  readerId: string | undefined,
): LibraryGroup {
  return shown.some(
    (item) => item.kind === "list" && groupOf(item, readerId) === "mine",
  )
    ? "mine"
    : "shared";
}

/**
 * By name, the way this reader reads an alphabet. Both servers sort by bytes,
 * where "Ärzte" lands after "Zahnärzte", and two merged reads would interleave
 * by neither order. The key breaks a tie so a re-read never reshuffles.
 */
export function sortForReader(
  items: readonly LibraryItem[],
  locale: Locale,
): LibraryItem[] {
  return [...items].sort(
    (one, other) =>
      forReader(nameOf(one), nameOf(other), locale) ||
      stable(keyOf(one), keyOf(other)),
  );
}

/** Whether the reader has narrowed the library at all. */
export function isCut(cut: LibraryCut): boolean {
  return cut.type !== "all" || cut.q.trim() !== "";
}

/**
 * The rows the cut leaves. The search matches the name or the caption, in any
 * case, because the caption is what a reader remembers a filter by.
 */
export function cutLibrary(
  items: readonly LibraryItem[],
  cut: LibraryCut,
  captionOf: (item: LibraryItem) => string,
): LibraryItem[] {
  const words = searchWords(cut.q);
  return items.filter(
    (item) =>
      (cut.archived || !isArchived(item)) &&
      (cut.type === "all" || typeOf(item) === cut.type) &&
      holdsEveryWord(words, [nameOf(item), captionOf(item)]),
  );
}

export type PillCounts = Readonly<Record<CoreLibraryType | "all", number>>;

/** Counted under the search, so a pill reads 0 before it is pressed onto
 * nothing. Absent while `partial`: the number would be a floor. */
export function pillCounts(
  items: readonly LibraryItem[],
  cut: LibraryCut,
  captionOf: (item: LibraryItem) => string,
  partial: boolean,
): PillCounts | undefined {
  if (partial) {
    return undefined;
  }
  const counts = {
    all: 0,
    contacts: 0,
    companies: 0,
    deals: 0,
    leads: 0,
    projects: 0,
  };
  for (const item of cutLibrary(items, { ...cut, type: "all" }, captionOf)) {
    counts.all += 1;
    // An extension's kind has no pill, so it counts under All alone.
    const type = typeOf(item);
    if (!isExtensionEntityKind(type)) {
      counts[type] += 1;
    }
  }
  return counts;
}

/** Nothing saved yet: no live view or list, archived ones aside. */
export function isFirstRun(items: readonly LibraryItem[]): boolean {
  return items.every(isArchived);
}

/** Where a group's reads stand: still out, refused, or answered. */
export type GroupRead = "pending" | "failed" | "answered";

/** A group with rows or a read still out is drawn; an empty one only uncut, to
 * say what goes there. A refused read is said above the groups instead. */
export function visibleGroups(
  groups: readonly LibraryGroup[],
  shown: readonly LibraryItem[],
  readerId: string | undefined,
  cut: boolean,
  readOf: (group: LibraryGroup) => GroupRead,
): LibraryGroup[] {
  return groups.filter((group) => {
    if (shown.some((item) => groupOf(item, readerId) === group)) {
      return true;
    }
    const read = readOf(group);
    return (
      read === "pending" || (read === "answered" && !cut && shown.length > 0)
    );
  });
}

/** What hid every row, so the one verb that undoes it clears that and no more. */
export function hiddenBy(cut: LibraryCut): "search" | "type" | "both" | null {
  const searched = cut.q.trim() !== "";
  const typed = cut.type !== "all";
  if (searched && typed) {
    return "both";
  }
  if (searched) {
    return "search";
  }
  return typed ? "type" : null;
}

export type CutShortRead = "views" | "lists";

/** Each cut-short read is said once: the saved views under the first group
 * drawn, where they file, and the lists under the last. With no group drawn,
 * both belong to `null`, said on the page itself. */
export function cutShortNotes(
  groups: readonly LibraryGroup[],
  cutShort: Readonly<Record<CutShortRead, boolean>>,
): (group: LibraryGroup | null) => CutShortRead[] {
  const home: Record<CutShortRead, LibraryGroup | null> = {
    views: groups.at(0) ?? null,
    lists: groups.at(-1) ?? null,
  };
  return (group) =>
    (["views", "lists"] as const).filter(
      (read) => cutShort[read] && home[read] === group,
    );
}
