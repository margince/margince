// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { routeHash } from "./router";
import { hashWithParams, type UrlParams } from "./urlstate";
import { viewOfFilter, type WorklistView } from "./worklistviews";

type Worklist = components["schemas"]["Worklist"];
export const WORKLIST_FILTER_PARAM = "filter";
export const WORKLIST_VIEW_PARAM = "queue_view";

/** The queue entry a Home row asked the drawer to show: `deal:<id>`, `lead:<id>` or an other-work key. */
export const QUEUE_ITEM_PARAM = "queue_item";

/** Whether these dials open Home's Worklist panel. */
export const drawerOpen = (params: UrlParams): boolean =>
  params.get("queue") === "1";

export function worklistLaneTarget(
  filter: NonNullable<Worklist["filter"]>,
  scope: NonNullable<Worklist["scope"]> = "mine",
) {
  const view = viewOfFilter(filter);
  const params = new Map<string, string>(
    view === "decisions" || view === "system"
      ? [[WORKLIST_VIEW_PARAM, view]]
      : [[WORKLIST_FILTER_PARAM, filter]],
  );
  params.set("queue", "1");
  if (scope !== "mine") params.set("queue_scope", scope);
  return { route: { screen: "home" } as const, params };
}

export function worklistLaneHref(
  filter: NonNullable<Worklist["filter"]>,
  scope: NonNullable<Worklist["scope"]> = "mine",
) {
  const target = worklistLaneTarget(filter, scope);
  return hashWithParams(routeHash(target.route), target.params);
}

/** The dial naming the part of the Worklist a link opens it on. */
export const WORKLIST_SECTION_PARAM = "queue_at";
/** The Change history panel, last on the Worklist. */
export const CHANGE_HISTORY_SECTION = "history";

/** The reader's own Worklist screen on one view, not Home's drawer over today's folded rows. */
export function worklistViewTarget(view: WorklistView) {
  const params = new Map<string, string>([
    ["queue", "1"],
    ["queue_scope", "mine"],
  ]);
  if (view !== "today") params.set(WORKLIST_VIEW_PARAM, view);
  return { route: { screen: "home" } as const, params };
}

/** The Worklist, opened on its Change history panel. */
export function worklistHistoryHref() {
  return hashWithParams(
    routeHash({ screen: "home" }),
    new Map([
      ["queue", "1"],
      // The history panel is on the Worklist screen, not on Home's own day.
      ["queue_scope", "mine"],
      [WORKLIST_SECTION_PARAM, CHANGE_HISTORY_SECTION],
    ]),
  );
}

/** Worklist lanes can use the same underlying record ID. */
export function rowIdentity(
  item: Pick<components["schemas"]["WorklistItem"], "source" | "id">,
): string {
  return `${item.source}-${item.id}`;
}

export function waitingMessageHref(id: string) {
  const target = worklistLaneTarget("customer_waiting");
  target.params.set(
    "selected",
    rowIdentity({ source: "customer_waiting", id }),
  );
  return hashWithParams(routeHash(target.route), target.params);
}
