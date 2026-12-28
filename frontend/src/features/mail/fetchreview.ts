// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../../api/client";
import { throwProblemOr } from "../../lib/problem";

export async function fetchReview(reviewId: string) {
  const { data, error, response } = await api.GET(
    "/communication-reviews/{id}",
    {
      params: { path: { id: reviewId } },
    },
  );
  // Success is a real 2xx with a body. Without one the modal would open empty.
  if (!response.ok || !data) {
    throwProblemOr(error, "The review could not be opened.", response.status);
  }
  return data;
}
