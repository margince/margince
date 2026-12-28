// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect } from "react";
import type { components } from "../../api/schema";
import { recordRoute } from "../../lib/entity";
import {
  type HomeDealRow,
  type HomeDeals,
  useHomeDeals,
} from "../../lib/homedeals";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";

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

/** Whether a deal row refers to the item: its source record or its task action. */
function dealRefersTo(deal: HomeDealRow, key: string): boolean {
  return [deal.source.ref?.id, deal.action?.task_id].some(
    (id) => !!id && key.endsWith(`-${id}`),
  );
}

/**
 * Opens what a mailed link names, once Home's read has answered. The mail links
 * any row of the day, so the item is found in three places, in this order.
 * Other work or a meeting opens as a click on its row does. A deal row that
 * cites the item, as its source or as its task, opens that deal. Anything else
 * opens the reader's full Worklist with that row selected, which is where every
 * row of the day lives. The dial is cleared only after one of these happened.
 */
export function useLinkedFocus(
  picked: string | undefined,
  open: (item: WorklistItem) => void,
) {
  const [params] = useUrlParams();
  const { navigateReplacing, replaceDial } = useAddressWriters();
  const key = params.get(FOCUS_PARAM) ?? undefined;
  const data = useHomeDeals(!!key || !!picked).data;
  useEffect(() => {
    if (!key || !data) return;
    const found = linkedItem(data, key);
    if (found) {
      open(found);
      replaceDial(FOCUS_PARAM, undefined);
      return;
    }
    const deal = data.deals.find((row) => dealRefersTo(row, key));
    const route = deal && recordRoute("deal", deal.id);
    if (route) {
      navigateReplacing(route);
      return;
    }
    navigateReplacing(
      { screen: "home" },
      new Map([
        ["queue", "1"],
        ["queue_scope", "mine"],
        ["selected", key],
      ]),
    );
  }, [key, data, open, navigateReplacing, replaceDial]);
  return data && picked ? linkedItem(data, picked) : undefined;
}

function linkedItem(data: HomeDeals, key: string) {
  return (
    data.other_work.find((item) => focusKey(item) === key) ??
    data.meetings.find((item) => focusKey(item) === key)
  );
}

/**
 * The Home address dial that selects one deal row. The morning mail links each
 * deal it names with it (mailcopy.HomeDealFragment).
 */
export const DEAL_PARAM = "deal";

/**
 * The deal row a mailed link selects. A deal Home no longer lists has closed
 * or moved to another owner since the mail. The link then opens its record in
 * its current state.
 */
export function useLinkedDeal(data: HomeDeals | undefined): string | undefined {
  const [params] = useUrlParams();
  const { navigateReplacing } = useAddressWriters();
  const id = params.get(DEAL_PARAM) ?? undefined;
  const listed = !!id && !!data?.deals.some((row) => row.id === id);
  useEffect(() => {
    if (!id || !data || listed) return;
    const route = recordRoute("deal", id);
    if (route) navigateReplacing(route);
  }, [id, data, listed, navigateReplacing]);
  return listed ? id : undefined;
}
