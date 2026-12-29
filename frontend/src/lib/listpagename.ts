// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import type { Screen } from "./router";

/**
 * The names of the list pages, which head themselves. The sidebar and the page
 * titles read them here too, so a rename reaches all of them.
 */
export const LIST_PAGE_NAMES = {
  contacts: "nav.contacts",
  companies: "nav.companies",
  leads: "nav.leads",
  deals: "nav.deals",
  projects: "nav.projects",
  partners: "nav.partners",
} as const satisfies Partial<Record<Screen, MessageKey>>;

/** The name a list page prints as its own heading. */
export function useListPageName(screen: keyof typeof LIST_PAGE_NAMES): string {
  return useT()(LIST_PAGE_NAMES[screen]);
}
