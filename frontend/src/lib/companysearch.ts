// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../api/client";
import type { RecordPickerCandidate } from "../design-system/recordpicker";
import { unwrap } from "./problem";

// The list leaves out the company that runs this installation. A picker that
// must offer it, as the relationship dialog does, asks with include_anchor.
export async function searchCompanies(
  query: string,
): Promise<RecordPickerCandidate[]> {
  const data = unwrap(
    await api.GET("/companies", {
      params: { query: { q: query, limit: 10 } },
    }),
  );
  return data.data.map((company) => ({
    id: company.id,
    name: company.display_name,
  }));
}
