// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { routeHash } from "./router";
import { hashWithParams, replaceDial, type UrlParams } from "./urlstate";
import { viewOfFilter } from "./worklistviews";

type Worklist = components["schemas"]["Worklist"];
export const WORKLIST_FILTER_PARAM = "filter";
export const WORKLIST_VIEW_PARAM = "queue_view";

/** The queue entry a Home row asked the drawer to show: `deal:<id>`, `lead:<id>` or an other-work key. */
export const QUEUE_ITEM_PARAM = "queue_item";

export const QUEUE_TOOL_PARAM = "queue_tool";

/** A tool the drawer opens over its pane: the meeting brief, Add task or the composer. */
export type QueueTool = "brief" | "plan" | "write";

const QUEUE_TOOLS: readonly QueueTool[] = ["brief", "plan", "write"];

export function queueToolOf(value: string | undefined): QueueTool | undefined {
  return QUEUE_TOOLS.find((tool) => tool === value);
}

/** Written after the press: the drawer's own open would clear a tool asked before it. */
export function openWithTool(
  onPress: () => void,
  tool: QueueTool | undefined,
): void {
  onPress();
  if (tool) replaceDial(QUEUE_TOOL_PARAM, tool);
}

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
