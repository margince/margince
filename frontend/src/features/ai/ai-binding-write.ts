// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import {
  fetchRouting,
  ROUTING_KEY,
  type RoutingRead,
} from "../../lib/ai-routing-query";
import { problemCode, problemCodeOf, throwProblem } from "../../lib/problem";
import {
  type DecisionTier,
  type SliceValue,
  sameSlice,
  sliceOf,
  withSlice,
} from "./ai-routing-slice";

type Routing = RoutingRead["routing"];

// Writing one slice of the routing document onto the latest one, and telling a
// colleague's edit to the same slice from one elsewhere.

// The slice moved under the editor between open and Save.
class SliceMoved extends Error {}

export function isConflict(error: unknown): boolean {
  return error instanceof SliceMoved || problemCodeOf(error) === "version_skew";
}

export function readLatest(
  queryClient: ReturnType<typeof useQueryClient>,
): Promise<RoutingRead> {
  return queryClient.fetchQuery({
    queryKey: ROUTING_KEY,
    queryFn: fetchRouting,
    staleTime: 0,
  });
}

// Puts one slice onto the latest document. A 409 means some write landed
// between the re-read and the PUT; it is retried once, because the re-read
// then tells a colleague's edit to ANOTHER lane — which is no conflict — from
// one to this lane, which throws SliceMoved as it would have at first.
export function writeSlice(
  latestRead: () => Promise<RoutingRead>,
  base: SliceValue,
  edit: SliceValue,
): Promise<RoutingRead> {
  return writeDocument(
    latestRead,
    (latest) => !sameSlice(sliceOf(latest, base), base),
    (latest) => withSlice(latest, edit),
  );
}

/**
 * Puts one task's decision tier onto the latest document. `base` is the tier
 * the sheet showed; a colleague's choice of another tier since is a conflict.
 */
export function writeTaskDecision(
  latestRead: () => Promise<RoutingRead>,
  task: string,
  base: DecisionTier,
  edit: DecisionTier,
): Promise<RoutingRead> {
  return writeDocument(
    latestRead,
    (latest) => (latest.task_decisions?.[task] ?? base) !== base,
    (latest) => ({
      ...latest,
      task_decisions: { ...latest.task_decisions, [task]: edit },
    }),
  );
}

async function writeDocument(
  latestRead: () => Promise<RoutingRead>,
  moved: (latest: Routing) => boolean,
  apply: (latest: Routing) => Routing,
): Promise<RoutingRead> {
  for (let attempt = 0; ; attempt++) {
    const latest = await latestRead();
    if (moved(latest.routing)) {
      throw new SliceMoved();
    }
    const { data, error, response } = await api.PUT("/ai/routing", {
      body: apply(latest.routing),
      // Always sent: an absent If-Match is an unconditional overwrite.
      headers: { "If-Match": latest.version },
    });
    if (error) {
      if (attempt === 0 && problemCode(error) === "version_skew") continue;
      throwProblem(error);
    }
    if (!data) throw new Error("AI routing unavailable");
    return { routing: data, version: response.headers.get("ETag") ?? "" };
  }
}
