// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { meFixture, WRITES_RECORDS } from "./mefixture";

export const buyerReview = {
  owner_id: meFixture({ allow: WRITES_RECORDS }).user.id,
  email: "jonas@example.test",
  writable: true,
  lead_intent: "buyer",
  suggest_deal: true,
  assessment_status: "review",
  assessment_reason: "Jonas asked for pricing for 25 seats.",
} as const;
