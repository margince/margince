// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The address of the meeting brief, on every record page that opens it: the
// contact page and the lead page. Its own file so a link builder can name the
// key without importing a lazy-loaded screen.

import { useUrlParams } from "./urlstate";

/** Which meeting to brief, on arrival. */
export const BRIEF_PARAM = "prep";

/**
 * Which meeting the address says to brief, and how to change it.
 *
 * Derived from the query rather than seeded from it, and the difference shows
 * on Back. A drawer held in useState stays open when the reader navigates back
 * out of it, since nothing tells it the address changed. Deriving makes Back
 * close it, which is what a reader pressing Back means.
 */
export function useBriefedMeeting(): [
  string | null,
  (activityId: string | null) => void,
] {
  const [params, setParams] = useUrlParams();
  const setBriefed = (activityId: string | null) => {
    const out = new Map(params);
    if (activityId) {
      out.set(BRIEF_PARAM, activityId);
    } else {
      out.delete(BRIEF_PARAM);
    }
    setParams(out);
  };
  return [params.get(BRIEF_PARAM) ?? null, setBriefed];
}
