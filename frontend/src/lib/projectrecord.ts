// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { skipToken, useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";

type Project = components["schemas"]["Project"];

/**
 * One project, whole — for the callers that need more of it than its name.
 *
 * `useEntityName` answers the question every EntityRef asks ("what do I call
 * this id?") and caches a bare string under a key they all share. The composer
 * needs the project KEY as well, to put in a subject line, and widening that
 * cache entry would change what every other reference holds. So this is a
 * second reader with its own key rather than a wider first one.
 *
 * Undefined id means no read: a caller with nothing to look up asks nothing.
 */
export function useProjectRecord(
  id?: string,
  enabled = true,
): {
  project: Project | null;
  settled: boolean;
} {
  const query = useQuery({
    // Under the ["project", id] prefix the edit and archive paths already
    // invalidate, so a renamed or archived project reaches this reader too. A
    // key outside that prefix would keep serving the old record for its whole
    // freshness window.
    queryKey: ["project", id, "record"],
    queryFn: id
      ? async ({ signal }) => {
          const { data, error } = await api.GET("/projects/{id}", {
            signal,
            params: { path: { id } },
          });
          // A project the reader may not open is not an error to shout about
          // here. The caller draws nothing either way, and a throw would take
          // the composer down over a record it only wanted to name.
          return error ? null : data;
        }
      : skipToken,
    enabled,
    staleTime: 60_000,
  });
  return {
    project: query.data ?? null,
    // Whether the read has finished, however it finished. A caller that states
    // a filing must not state it while the answer is still on its way.
    settled: Boolean(id) && !query.isPending,
  };
}
