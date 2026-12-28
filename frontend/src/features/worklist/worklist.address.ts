// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { currentParams, useUrlParams } from "../../lib/urlstate";
import { isUuid } from "../../lib/uuid";
import {
  drawerQueue,
  requestedScope,
  viewAndFilter,
} from "../../lib/worklistaddress";
import { WORKLIST_VIEW_PARAM } from "../../lib/worklistrouting";
import { DEFAULT_VIEW, type WorklistView } from "../../lib/worklistviews";
import type { WorklistFilter, WorklistScope } from "./worklist.queries";

/** Embedded queue state survives closing the drawer and follows shared links. */
export function useWorklistAddress(
  opensOn: string | undefined,
  embedded: boolean,
) {
  const [params, setParams] = useUrlParams();
  const [localOwner, setLocalOwner] = useState(
    opensOn && isUuid(opensOn) ? opensOn : "",
  );
  const scopeParam = embedded ? "queue_scope" : "scope";
  const viewParam = embedded ? WORKLIST_VIEW_PARAM : "view";
  const { scope, view, filter, owner } = embedded
    ? drawerQueue(params)
    : {
        scope: requestedScope(params.get(scopeParam), opensOn),
        ...viewAndFilter(params, viewParam),
        owner: localOwner,
      };
  const change = (key: string, value: string) => {
    const next = new Map(currentParams());
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next);
  };
  // A scope word and a named owner together are refused. So a scope pressed
  // over a colleague's queue opens the scope's own queue.
  const setScope = (next: WorklistScope) => {
    const params = new Map(currentParams());
    params.set(scopeParam, next);
    params.delete("owner");
    setLocalOwner("");
    setParams(params);
  };
  const setFilter = (next: WorklistFilter) =>
    change("filter", next === "all" ? "" : next);
  // A new view starts on all of it: a filter belongs to one view only.
  const setView = (next: WorklistView) => {
    const params = new Map(currentParams());
    params.delete("filter");
    if (next === DEFAULT_VIEW) params.delete(viewParam);
    else params.set(viewParam, next);
    setParams(params);
  };
  const setOwner = (next: string) => {
    if (embedded) change("owner", next);
    else setLocalOwner(next);
  };
  return {
    scope,
    view,
    filter,
    owner,
    setScope,
    setView,
    setFilter,
    setOwner,
  };
}
