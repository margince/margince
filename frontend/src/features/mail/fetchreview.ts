// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../../api/client";
import { throwProblem } from "../../lib/problem";

export async function fetchReview(reviewId: string) {
  const { data, error, response } = await api.GET(
    "/communication-reviews/{id}",
    {
      params: { path: { id: reviewId } },
    },
  );
  // Success is a real 2xx with a body. openapi-fetch reports a falsy error and
  // undefined data for a bodiless non-2xx, which would open an empty modal.
  if (!response.ok || !data) {
    throwProblem(error || { title: "The review could not be opened." });
  }
  return data;
}
