// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RecordTabId } from "./recordtaborder";
import { navigate, routeHash } from "./router";
import { hashWithParams, NO_URL_PARAMS, type UrlParams } from "./urlstate";

// The deal record's tabs and the one way to address one. The deal page and the
// links that mean its committee both read this list, so a rename fails to
// compile in both.
export const DEAL_TABS = [
  "overview",
  "history",
  "contacts",
  "room",
  "legal",
  "files",
] as const satisfies readonly RecordTabId[];

export type DealTab = (typeof DEAL_TABS)[number];

/** The query key that names the open tab: `#/deals/<id>?tab=contacts`. */
export const DEAL_TAB_PARAM = "tab";

/** isDealTab narrows a query value, which is any string a reader can type. */
export function isDealTab(value: string | null | undefined): value is DealTab {
  return DEAL_TABS.some((tab) => tab === value);
}

// Overview is the page's own address, so it carries no key.
function dealTabDials(tab: DealTab): UrlParams {
  return tab === "overview" ? NO_URL_PARAMS : new Map([[DEAL_TAB_PARAM, tab]]);
}

/** Opens one tab of a deal as a new history entry, so Back returns. */
export function openDealTab(id: string, tab: DealTab): void {
  navigate({ screen: "deals", id }, dealTabDials(tab));
}

export const DEAL_CHANGES_PARAM = "changes";

export function dealChangesHref(id: string): string {
  return hashWithParams(
    routeHash({ screen: "deals", id }),
    new Map([
      [DEAL_TAB_PARAM, "overview"],
      [DEAL_CHANGES_PARAM, "1"],
    ]),
  );
}
