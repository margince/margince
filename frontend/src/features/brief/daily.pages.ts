// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { flushSync } from "react-dom";
import { routeHash } from "../../lib/router";
import {
  hashWithParams,
  type UrlParams,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import { addressFrom, paramsFor } from "./brief.view";

/** The address dial that names the open section of the paper. */
export const DAILY_PAGE_PARAM = "daily";

export const DONE_DEAL_PARAM = "done_deal";

export function dailyChangeHref(id: string): string {
  return hashWithParams(
    routeHash({ screen: "home" }),
    new Map([
      [DAILY_PAGE_PARAM, "deals"],
      [DONE_DEAL_PARAM, id],
    ]),
  );
}

/** The paper's pages. Last week is a page of its own address, `view=weekly`. */
export const DAILY_TABS = [
  "front",
  "deals",
  "leads",
  "meetings",
  "week",
] as const;
export type DailyTab = (typeof DAILY_TABS)[number];
export type DailyPage = Exclude<DailyTab, "week">;

export function dailyPageOf(params: UrlParams): DailyPage {
  const asked = params.get(DAILY_PAGE_PARAM);
  return asked === "deals" || asked === "leads" || asked === "meetings"
    ? asked
    : "front";
}

/** Opens a page of the paper. The week read last stays in the address. */
export function useOpenTab(): (tab: DailyTab) => void {
  const [params, setParams] = useUrlParams();
  const { replaceDial } = useAddressWriters();
  return (tab) => {
    const address = addressFrom(params);
    const weekly = address.view === "weekly";
    const page = tab === "front" || tab === "week" ? undefined : tab;
    if (!weekly && tab !== "week") return replaceDial(DAILY_PAGE_PARAM, page);
    const next = new Map(
      paramsFor(
        { ...address, view: tab === "week" ? "weekly" : "morning" },
        params,
      ),
    );
    if (page) next.set(DAILY_PAGE_PARAM, page);
    else next.delete(DAILY_PAGE_PARAM);
    setParams(next);
  };
}

/** The sections a front-page block can hand its reader on to. */
export type SectionPage = "deals" | "leads";

// The link disappears on navigation, so focus moves to the section title.

export function useOpenSection(): (page: SectionPage) => void {
  const { replaceDial } = useAddressWriters();
  return (page) => {
    flushSync(() => replaceDial(DAILY_PAGE_PARAM, page));
    document.querySelector(".daily")?.scrollIntoView({ block: "start" });
    document
      .getElementById(`home-${page}`)
      ?.querySelector<HTMLElement>("h2")
      ?.focus({ preventScroll: true });
  };
}
