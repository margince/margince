// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { flushSync } from "react-dom";
import { useAddressWriters } from "../../lib/urlstate";

/** The address dial that names the open section of the paper. */
export const DAILY_PAGE_PARAM = "daily";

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
