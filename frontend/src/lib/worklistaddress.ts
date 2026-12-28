// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Which part of the Worklist an address names. Home's drawer and the Worklist
// both read it here, so one link cannot open two different queues.

import { isUuid } from "./uuid";
import { WORKLIST_FILTER_PARAM, WORKLIST_VIEW_PARAM } from "./worklistrouting";
import type { Worklist } from "./worklisttypes";
import {
  VIEW_PILLS,
  viewFromAddress,
  viewOfFilter,
  type WorklistView,
} from "./worklistviews";

type WorklistFilter = NonNullable<Worklist["filter"]>;
type WorklistScope = Worklist["scope"];

/** The scope an address names by itself: `#/worklist/unassigned`. */
const UNASSIGNED: WorklistScope = "unassigned";

// The buttons, and two old category values: a link naming one opens that view.
const FILTERS = [
  ...VIEW_PILLS.today,
  "decisions",
  "system",
] as const satisfies readonly WorklistFilter[];

// Narrowings that a count on another screen links to, so the count and its link
// read one filter. No view draws a button for them.
const LINKED_ONLY = [
  "prospecting",
  "urgent",
  "except_decisions",
  "changed_since_brief",
] as const satisfies readonly WorklistFilter[];

/** A narrowing that only a link can ask for. */
type LinkedOnlyFilter = (typeof LINKED_ONLY)[number];

/** Every filter an address can name. */
const ADDRESSABLE: readonly WorklistFilter[] = [...FILTERS, ...LINKED_ONLY];

/**
 * The filter the address asks for. A value this build does not know reads as
 * `all`, because the server's list grows and a pasted link must still open.
 */
export function worklistFilterFrom(
  params: ReadonlyMap<string, string>,
): WorklistFilter {
  const asked = params.get(WORKLIST_FILTER_PARAM);
  return ADDRESSABLE.find((value) => value === asked) ?? "all";
}

/** Whether only a link asks for this filter, so its caption must name it. */
export function isLinkedOnlyFilter(
  filter: WorklistFilter,
): filter is LinkedOnlyFilter {
  return (LINKED_ONLY as readonly WorklistFilter[]).includes(filter);
}

/**
 * The queue a drawer's dials name: the same read the drawer makes from them,
 * for a record continuing that queue after the drawer has closed.
 */
export function drawerQueue(params: ReadonlyMap<string, string>): Readonly<{
  scope: WorklistScope;
  view: WorklistView;
  filter: WorklistFilter;
  owner: string;
}> {
  // An owner the address cannot name opens the reader's own queue: the server
  // refuses a malformed id, and its Retry could only be refused again.
  const asked = params.get("owner") ?? "";
  const owner = isUuid(asked) ? asked : "";
  return {
    scope: requestedScope(params.get("queue_scope")),
    ...viewAndFilter(params, WORKLIST_VIEW_PARAM),
    owner,
  };
}

/**
 * The view and the filter inside it. An old `filter=decisions|system` link
 * opens that view with every row in it. A filter the view does not hold falls
 * back to all of the view, and only Today has filters of its own.
 */
export function viewAndFilter(
  params: ReadonlyMap<string, string>,
  viewParam: string,
): Readonly<{ view: WorklistView; filter: WorklistFilter }> {
  const asked = worklistFilterFrom(params);
  const view = viewFromAddress(params.get(viewParam), asked);
  const home = viewOfFilter(asked);
  return { view, filter: home === "today" && view === "today" ? asked : "all" };
}

export function requestedScope(
  value: string | undefined,
  opensOn?: string,
): WorklistScope {
  if (
    value === "mine" ||
    value === "team" ||
    value === "all" ||
    value === UNASSIGNED
  )
    return value;
  return opensOn === UNASSIGNED ? UNASSIGNED : "mine";
}
