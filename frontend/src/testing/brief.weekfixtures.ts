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

const priced = (
  deal: WeeklyReview["deals"][number],
  minor: number | null,
): WeeklyReview["deals"][number] => ({
  ...deal,
  amount_minor_at_close: minor,
  currency_at_close: "EUR",
});

/** A busy week: every lane answered, and each closed deal with its amount.
 *  Its wins sum to the week's won value and its counts to the deals listed,
 *  so no two figures on the page disagree. */
export const busyWeek: WeeklyReview = {
  ...wholeWeek,
  narrative: null,
  narrated_at: null,
  counts: { ...wholeWeek.counts, deals_won: 3, deals_lost: 1, deals_moved: 1 },
  deals: [
    ...wholeWeek.deals.map((deal) =>
      priced(
        deal,
        { won: 58_000_00, lost: 31_000_00, moved: null }[deal.outcome],
      ),
    ),
    priced(
      {
        deal_id: "01a04000-0000-7000-8000-00000000000e",
        label: "Lindqvist Studio — Lizenzen",
        outcome: "won",
        occurred_at: "2026-06-30T11:00:00Z",
      },
      26_500_00,
    ),
    priced(
      {
        deal_id: "01a04000-0000-7000-8000-00000000000f",
        label: "Hafen Kontor — Wartung",
        outcome: "won",
        occurred_at: "2026-07-03T15:00:00Z",
      },
      12_000_00,
    ),
  ],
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
  reps: [
    {
      user_id: "00000000-0000-4000-8000-0000000000b1",
      display_name: "Lena Fischer",
      deals_won: 2,
      leads_breached: 0,
      meetings_held: 6,
      commitments_due: 2,
      commitments_kept: 2,
      help_requested: 0,
      focus_kind: "strong_week",
      focus_label: "Fastest first response on the team",
      patterns: [],
    },
    {
      user_id: "00000000-0000-4000-8000-0000000000b2",
      display_name: "Tobias Kern",
      deals_won: 1,
      leads_breached: 1,
      meetings_held: 4,
      commitments_due: 2,
      commitments_kept: 1,
      help_requested: 1,
      focus_kind: "help_requested",
      focus_label: "Asked for help on the Hansa renewal",
      patterns: [],
    },
  ],
  agenda: [
    "00000000-0000-4000-8000-0000000000b2",
    "00000000-0000-4000-8000-0000000000b1",
  ],
  quality: {
    proposals_accepted: 4,
    proposals_rejected: 1,
    auto_change_reversals: 0,
  },
  coverage: [
    {
      period_kind: "month",
      base_currency: "EUR",
      basis: "historical_median",
      coverage_bp: 8_200,
      replan_recommended: true,
    },
    {
      period_kind: "quarter",
      base_currency: "EUR",
      absent: "insufficient_history",
      replan_recommended: false,
    },
  ],
};

/** A catalog line holding the fixtures' week as the zoom writes it, as a
 *  pattern: Intl puts its own spaces around the range's dash. */
export function weekLine(template: string, anchored = true): RegExp {
  const [before = "", after = ""] = template
    .split("{week}")
    .map((part) => part.replace(/[.*+?^$()|[\]\\]/g, "\\$&"));
  const line = `${before}29 Jun\\s*[–-]\\s*5 Jul${after}`;
  return new RegExp(anchored ? `^${line}$` : line);
}
