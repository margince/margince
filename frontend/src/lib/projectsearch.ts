// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../api/client";
import type { RecordPickerCandidate } from "../design-system/recordpicker";
import { unwrap } from "./problem";

// The projects this reader may see, not only those already linked to the
// record: a picker offers the ones the record can still join.
export async function searchProjects(
  query: string,
): Promise<RecordPickerCandidate[]> {
  const data = unwrap(
    await api.GET("/projects", {
      params: { query: { q: query, limit: 10 } },
    }),
  );
  // The key tells two projects of one name apart.
  return (data?.data ?? []).map((project) => ({
    id: project.id,
    name: project.key ? `${project.name} · ${project.key}` : project.name,
  }));
}
