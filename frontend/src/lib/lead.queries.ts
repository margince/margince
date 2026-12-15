// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { queryOptions } from "@tanstack/react-query";
import { api } from "../api/client";
import { leadKey } from "./leadkeys";
import { unwrap } from "./problem";

/** The lead row, under the key every lead write invalidates (leadkeys.ts). */
export function leadQuery(id: string) {
  return queryOptions({
    queryKey: leadKey(id),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/leads/{id}", { signal, params: { path: { id } } }),
      ),
  });
}
