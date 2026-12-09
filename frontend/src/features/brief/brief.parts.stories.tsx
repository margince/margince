// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { pipelineRows, report } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefGlance } from "./brief.glance";
import { PlanSection } from "./brief.plan";

// Brief, one part at a time.
//
// `brief.stories.tsx` documents the whole morning; this file documents the
// pieces of it that have no file of their own, because each has states the
// assembled page can only show one of at a time — a briefing whose day has not
// answered, a week nobody has planned. Same fixtures as the page (`brief.fixtures.ts`), so a part cannot
// drift from the page it is part of.
//
// The feed, the decisions deck and the schedule are NOT here: each now
// ships its own co-located story file, and a second frame for the same
// component in this one is a second answer to how that component draws.
//
// Read every frame in BOTH themes with the toolbar's Theme control. Nothing here
// is theme-aware in its own right, which is exactly why it needs looking at:
// every colour is a `color-mix()` of a canonical token, so a surface can be
// correct in light and wrong in dark.
//
// The clock is a fixed instant everywhere it is read. The greeting band would
// otherwise say something different every time somebody opened the catalog.

const NOW = Date.parse("2026-08-21T07:30:00Z");
const NOW_DATE = new Date(NOW);

/** The routes the parts fan out to. */
const PART_ROUTES: RouteMap = {
  "GET /me": meRoute({}),
  "GET /projects/01a00000-0000-7000-8000-000000000001": () =>
    jsonResponse({
      id: "01a00000-0000-7000-8000-000000000001",
      name: "ERP replacement",
    }),
  "GET /projects/01a00000-0000-7000-8000-000000000002": () =>
    jsonResponse({
      id: "01a00000-0000-7000-8000-000000000002",
      name: "Depot rollout",
    }),
  "POST /reports/deals-by-stage": () => report(pipelineRows),
  "GET /companies/company-nordwind": () =>
    jsonResponse({ id: "company-nordwind", display_name: "Nordwind Logistik" }),
  "GET /companies/company-acme": () =>
    jsonResponse({ id: "company-acme", display_name: "Acme Fördertechnik" }),
};

/** One part, with the reads it makes answered and nothing else reachable. */
function part(node: React.ReactNode, routes: RouteMap = PART_ROUTES) {
  return () => {
    installFetchStub(routes);
    return <StoryProviders>{node}</StoryProviders>;
  };
}

const meta: Meta = {
  title: "Shell/Home/Parts",
};
export default meta;
type Story = StoryObj;

// ── The briefing ────────────────────────────────────────────────────────────

// A day with work in it, for the opening sentence. The sentence names the FIRST
// row through the same helpers the queue prints it with, so a story that passed
// no queue would show the block without the thing it exists to say.
const GLANCE_DAY = {
  as_of: "2026-06-10T06:00:00Z",
  scope: "mine",
  scope_options: ["mine"],
  queue: [
    {
      id: "g1",
      source: "waiting_customer",
      category: "customer_waiting",
      title: "Aster Handel",
      because: [],
      actions: ["open"],
      dispositions: [],
      overdue: false,
    },
    {
      id: "g2",
      source: "task",
      category: "housekeeping",
      title: "Send the Weber quote",
      because: [],
      actions: ["open"],
      dispositions: [],
      overdue: false,
    },
  ],
  counts: [],
  reach: [],
  sources_unavailable: [],
  summary: { total: 2, urgent: 1 },
} as unknown as Parameters<typeof BriefGlance>[0]["day"];

// A week that closed with a result and a debt — the two things the weekly's
// opening sentence is built from.
const GLANCE_WEEK = {
  local_week_start: "2026-06-29",
  generated_at: "2026-07-06T03:00:00Z",
  counts: {
    tasks_due: 6,
    tasks_done: 4,
    tasks_carried_over: 2,
    deals_moved: 3,
    deals_won: 2,
    deals_lost: 0,
    proposals_accepted: 1,
    proposals_rejected: 0,
    brief_items_acted: 5,
    brief_items_dismissed: 1,
    commitments_due: 4,
    commitments_kept: 2,
    leads_routed: 7,
    leads_answered_in_target: 6,
    leads_breached: 1,
    meetings_held: 5,
    meetings_with_next_step: 4,
  },
  pipeline: {
    won_minor: 4200000,
    created_minor: 0,
    lost_minor: 0,
    currency: "EUR",
  },
} as unknown as Parameters<typeof BriefGlance>[0]["week"];

// The header the Brief opens with: the greeting over the reader's name, then
// the date and one composed sentence about the day on one line.
export const Glance: Story = {
  render: part(
    <BriefGlance
      view="morning"
      day={GLANCE_DAY}
      week={null}
      firstName="Lena"
      now={NOW_DATE}
    />,
  ),
};

// The name has not arrived yet. The greeting is drawn anyway, because the hour
// is known either way and a header that waited for `/me` would move under the
// reader a moment after they started reading it.
export const GlanceUnnamed: Story = {
  render: part(
    <BriefGlance
      view="morning"
      day={GLANCE_DAY}
      week={null}
      firstName={null}
      now={NOW_DATE}
    />,
  ),
};

// The weekly composes its sentence from the counts the week was frozen with.
// The ranked queue describes this morning, and would read as the wrong week.
// It draws the morning's shape: the week over its days, then one line of facts.
export const GlanceWeekly: Story = {
  render: part(
    <BriefGlance
      view="weekly"
      day={GLANCE_DAY}
      week={GLANCE_WEEK}
      firstName="Lena"
      now={NOW_DATE}
    />,
  ),
};

// A week nobody has written yet. The standing line says nothing about it,
// because there is nothing yet to say — never a quiet-week claim, which would
// tell a rep their week was calm on no evidence. It is drawn at the composed
// sentence's own face, not as a caption: in the slot the page opens with, a
// caption reads as a footnote.
export const GlanceWeeklyUnread: Story = {
  render: part(
    <BriefGlance
      view="weekly"
      day={GLANCE_DAY}
      week={undefined}
      firstName="Lena"
      now={NOW_DATE}
    />,
  ),
};

// ── The week ahead ──────────────────────────────────────────────────────────

/** The plan reads, for a seat holding the grants each control asks for. */
const PLAN_ROUTES: RouteMap = {
  ...PART_ROUTES,
  "GET /me": meRoute(
    { weekly_plan: ["read", "create", "update"] },
    { roles: ["rep"] },
  ),
  "GET /weekly-plans/current": () =>
    jsonResponse({
      id: "p1",
      local_week_start: "2026-06-08",
      status: "open",
      commitments: [
        {
          id: "c1",
          label: "Call the Aster buyer back",
          state: "open",
          position: 1,
          due_on: "2026-06-11",
          help_requested: null,
          manager_response: null,
          manager_user_id: null,
          responded_at: null,
          completed_at: null,
        },
      ],
    }),
};

// The week a rep is keeping. Ticking a box stages it and reveals Save; nothing
// reaches the wire until then, which is why these are checkboxes and not
// switches.
export const Plan: Story = {
  render: part(<PlanSection />, PLAN_ROUTES),
};

// No plan yet, and this seat may open one. The sentence is a fact about the
// week; the button is the act.
export const PlanNone: Story = {
  render: part(<PlanSection />, {
    ...PLAN_ROUTES,
    "GET /weekly-plans/current": () => new Response(null, { status: 204 }),
  }),
};

// A seat the server refuses. The week is still reported — withholding it would
// say the reader had planned nothing — and every write verb is absent, with the
// posture said once rather than a refusal repeated on each row.
export const PlanReadOnly: Story = {
  render: part(<PlanSection />, {
    ...PLAN_ROUTES,
    "GET /me": meRoute({ weekly_plan: ["read"] }, { roles: ["read_only"] }),
  }),
};
