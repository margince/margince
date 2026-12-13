// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect } from "react";
import type { components } from "../../api/schema";
import { useHomeDeals } from "../../lib/homedeals";
import { replaceDial, useUrlParams } from "../../lib/urlstate";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * The Home address dial that opens one piece of work, as a click on its row
 * does. The morning mail links each item it lists with it
 * (mailcopy.WorkItemFragment).
 */
export const FOCUS_PARAM = "focus";

/** The key the mail puts in the dial: the item's source and id, since ids repeat across sources. */
export const focusKey = (item: Pick<WorklistItem, "source" | "id">): string =>
  `${item.source}-${item.id}`;

/**
 * Opens the item a mailed link names, once Home's read has answered, then
 * clears the dial so a later refresh does not open it again. A key the day no
 * longer lists is cleared and opens nothing.
 */
export function useLinkedFocus(open: (item: WorklistItem) => void): void {
  const [params] = useUrlParams();
  const key = params.get(FOCUS_PARAM) ?? undefined;
  const data = useHomeDeals().data;
  useEffect(() => {
    if (!key || !data) return;
    const found = [...data.other_work, ...data.meetings].find(
      (item) => focusKey(item) === key,
    );
    if (found) open(found);
    replaceDial(FOCUS_PARAM, undefined);
  }, [key, data, open]);
}
