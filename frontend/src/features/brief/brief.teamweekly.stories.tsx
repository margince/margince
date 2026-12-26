// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import {
  sharedWeeklyNumbers,
  weeklyOutlook,
} from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TeamWeeklySection } from "./brief.teamweekly";
import { TeamAgenda } from "./brief.teamweeklyagenda";
import { TeamCoverage, TeamQuality } from "./brief.teamweeklycoverage";
import type { TeamWeeklyReview } from "./teamweekly.queries";

const TEAM = "00000000-0000-4000-8000-0000000000a1";

const REVIEW: TeamWeeklyReview = {
  id: "00000000-0000-4000-8000-0000000000f1",
  team_id: TEAM,
  team_name: "Nord",
  local_week_start: "2026-06-29",
  generated_at: "2026-07-06T06:00:00Z",
  as_of: "2026-07-06T06:00:00Z",
  numeric_summary: sharedWeeklyNumbers,
  reps_unread: 0,
  counts: {
    reps_counted: 3,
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
      user_id: "u-lena",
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
      user_id: "u-tobias",
      display_name: "Tobias Kern",
      deals_won: 1,
      leads_breached: 1,
      meetings_held: 4,
      commitments_due: 2,
      commitments_kept: 1,
      help_requested: 1,
      focus_kind: "help_requested",
      focus_label: "Asked for help on the Hansa renewal",
      patterns: [
        {
          kind: "help_requested",
          label: "Asked for help on the Hansa renewal",
        },
        { kind: "leads_breached", label: "1 lead answered late" },
      ],
    },
    {
      user_id: "u-mira",
      display_name: "Mira Vogt",
      deals_won: 0,
      leads_breached: 0,
      meetings_held: 0,
      commitments_due: 0,
      commitments_kept: 0,
      help_requested: 0,
      focus_kind: "quiet_week",
      focus_label: "A quiet week",
      patterns: [],
    },
  ],
  agenda: ["u-tobias", "u-lena", "u-mira"],
  outlook: weeklyOutlook,
  quality: {
    proposals_accepted: 14,
    proposals_rejected: 2,
    auto_change_reversals: 1,
  },
  coverage: [
    {
      period_kind: "month",
      basis: "manager_call",
      coverage_bp: 8_200,
      base_currency: "EUR",
      replan_recommended: true,
    },
    {
      period_kind: "quarter",
      basis: "historical_median",
      coverage_bp: 13_400,
      base_currency: "EUR",
      replan_recommended: false,
    },
  ],
  replan_recommended: true,
};

const meta: Meta = {
  title: "Shell/Home/Team week",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function framed(node: ReactNode, answer: () => Response) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"], lead: ["read"] }),
      "GET /weekly-reviews/team": answer,
    });
    return <StoryProviders>{node}</StoryProviders>;
  };
}
const answered = () => jsonResponse(REVIEW);

/** A whole week of a team of three. */
export const WholeWeek: Story = {
  render: framed(<TeamWeeklySection teamId={TEAM} />, answered),
};

/** The team's first week has not closed, so there is nothing to show yet. */
export const NoWeekYet: Story = {
  render: framed(
    <TeamWeeklySection teamId={TEAM} />,
    () => new Response(null, { status: 204 }),
  ),
};

/** The one who asked for help comes first, and a quiet week still has a line. */
export const Agenda: Story = {
  render: framed(<TeamAgenda review={REVIEW} />, answered),
};

/** The month is short of its call and the quarter holds. */
export const CoverageAndQuality: Story = {
  render: framed(
    <div className="form-stack">
      <TeamCoverage review={REVIEW} />
      <TeamQuality review={REVIEW} />
    </div>,
    answered,
  ),
};
