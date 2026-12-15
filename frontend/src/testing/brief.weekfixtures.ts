// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import {
  beforeHistoryWeeklyNumbers,
  firstWeek,
  WEEK_START,
  type WeeklyReview,
  wholeWeek,
  zeroWeekCounts,
} from "./brief.fixtures";

/** A busy week: every lane answered, and each closed deal with its amount. */
export const busyWeek: WeeklyReview = {
  ...wholeWeek,
  narrative: null,
  narrated_at: null,
  deals: wholeWeek.deals.map((deal, index) => ({
    ...deal,
    amount_minor_at_close: [185_000_00, 42_000_00, 64_000_00][index] ?? null,
    currency_at_close: "EUR",
  })),
};

/** A quiet week: one meeting and a little mail, no deal decided. */
export const quietWeek: WeeklyReview = {
  ...firstWeek,
  counts: {
    ...zeroWeekCounts,
    meetings_held: 1,
    meetings_with_next_step: 1,
  },
  daily_activity: (
    [
      ["2026-06-29", 2, 0, 0],
      ["2026-06-30", 0, 1, 0],
      ["2026-07-01", 1, 0, 1],
      ["2026-07-02", 0, 0, 0],
      ["2026-07-03", 0, 0, 0],
      ["2026-07-04", 0, 0, 0],
      ["2026-07-05", 0, 0, 0],
    ] as const
  ).map(([day, emails_sent, calls_logged, meetings_held]) => ({
    day,
    emails_sent,
    calls_logged,
    meetings_held,
  })),
};

/** A week no source had reached yet: nothing logged and nothing to count. */
export const emptyWeek: WeeklyReview = {
  ...firstWeek,
  counts: zeroWeekCounts,
  numeric_summary: beforeHistoryWeeklyNumbers,
  daily_activity: quietWeek.daily_activity?.map((day) => ({
    ...day,
    emails_sent: 0,
    calls_logged: 0,
    meetings_held: 0,
  })),
};

export const TEAM_NORD = "00000000-0000-4000-8000-0000000000a1";

/** One team's closed week, both colleagues counted. */
export const teamWeek: components["schemas"]["TeamWeeklyReview"] = {
  id: "00000000-0000-4000-8000-0000000000f1",
  team_id: TEAM_NORD,
  team_name: "Nord",
  local_week_start: WEEK_START,
  generated_at: "2026-07-06T02:10:00Z",
  as_of: "2026-07-06T02:10:00Z",
  reps_unread: 0,
  counts: {
    reps_counted: 2,
    deals_won: 3,
    deals_lost: 1,
    deals_moved: 5,
    leads_routed: 10,
    leads_answered_in_target: 9,
    leads_breached: 1,
    meetings_held: 10,
    meetings_with_next_step: 5,
    commitments_due: 4,
    commitments_kept: 3,
  },
  reps: [],
  agenda: [],
};
