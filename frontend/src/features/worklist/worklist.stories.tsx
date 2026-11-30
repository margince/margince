import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  emptyListAnswer,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { WorklistScreen } from "./worklist";

// The ranked queue, in the three readings that matter: a full day, a clear one,
// and one the page could not read the whole of.

type Worklist = components["schemas"]["Worklist"];
type TeamBoard = components["schemas"]["TeamBoard"];

// A team with somebody carrying more than the rest, which is what a lead opens
// the board to find.
const aLoadedTeam: TeamBoard = {
  as_of: "2026-08-31T09:00:00Z",
  members: [
    {
      user_id: "00000000-0000-4000-8000-000000000001",
      display_name: "Lena Fischer",
      activation: "active",
      counts: { waiting: 14, at_risk: 3, overdue: 6, promises_due: 2 },
    },
    {
      user_id: "00000000-0000-4000-8000-000000000002",
      display_name: "Marc Weber",
      activation: "active",
      counts: { waiting: 2, at_risk: 0, overdue: 0, promises_due: 0 },
    },
    {
      user_id: "00000000-0000-4000-8000-000000000003",
      display_name: "Sofia Ruiz",
      activation: "active",
      counts: { waiting: 0, at_risk: 1, overdue: 0, promises_due: 4 },
    },
  ],
  unassigned: { waiting: 3, at_risk: 0, overdue: 1, promises_due: 0 },
  truncated: false,
};

// The board is fetched by the screen whenever the reader's scope reaches
// `team`, so the day stub has to answer it: matching /worklist alone would hand
// the board a Worklist and the table would draw from a shape it does not have.
function stubDay(day: Worklist, board: TeamBoard = aLoadedTeam) {
  globalThis.fetch = (async (input: RequestInfo | URL): Promise<Response> => {
    const url = String(input instanceof Request ? input.url : input);
    if (url.includes("/worklist/team")) {
      return jsonResponse(board);
    }
    if (url.includes("/worklist")) {
      return jsonResponse(day);
    }
    return emptyListAnswer(input);
  }) as typeof fetch;
}

const meta: Meta<typeof WorklistScreen> = {
  title: "Records/Worklist/Page",
  component: WorklistScreen,
  parameters: { layout: "fullscreen" },
};
export default meta;

type Story = StoryObj<typeof WorklistScreen>;

// A seller's ordinary morning: a customer waiting at the top, a material deal
// under it, and the routine decisions last — which is the whole point of the
// ordering. On the surface this replaces, the decisions came first.
export const AFullDay: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine", "unassigned", "team", "all"],
      summary: { urgent: 1, due: 2, lower_priority: 3, total: 5 },
      sources_unavailable: [],
      reach: [],
      // A full day: money drifting, buyers waiting, a decision pile.
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: 384_500_00,
        revenue_currency: "EUR",
        buyer_replies: 14,
        prospecting: 3,
        review: 27,
        more_available: false,
      },
      // More work than the page carries, which is the ordinary case and the one
      // these figures exist for: four decisions sit behind the single row drawn.
      counts: [
        {
          category: "customer_waiting",
          considered: 1,
          shown: 1,
          more_available: false,
        },
        {
          category: "deals_at_risk",
          considered: 1,
          shown: 1,
          more_available: false,
        },
        { category: "tasks", considered: 1, shown: 1, more_available: false },
        {
          category: "decisions",
          considered: 5,
          shown: 1,
          more_available: false,
        },
      ],
      // Every band in draw order, including the one no row reaches — which is
      // what the page needs to say "no new pipeline work waiting" rather than
      // silently starting at the next heading.
      bands: [
        { band: "now", shown: 2 },
        { band: "build_pipeline", shown: 0 },
        { band: "keep_momentum", shown: 1 },
        { band: "review", shown: 1 },
      ],
      queue: [
        {
          occurred_precision: "instant",
          id: "waiting-1",
          band: "now",
          source: "customer_waiting",
          category: "customer_waiting",
          level: 1,
          consequence: "buyer_waits",
          title: "Re: pricing for the retrofit",
          because: [
            { kind: "buyer_wrote_last" },
            { kind: "waiting_days", value: { kind: "days", days: 83 } },
          ],
          // Whose thread it is, and which side wrote last — the server puts
          // both on the row, so the queue answers it without opening her.
          contact: {
            id: "01a05500-0000-7000-8000-0000000000c1",
            label: "Kirsten Vogel",
            touch: {
              last_inbound_at: "2026-06-09T08:12:00Z",
              last_outbound_at: "2026-05-30T15:40:00Z",
            },
          },
          above_next: {
            comparator: "level",
            mine: { kind: "level", level: 1 },
            theirs: { kind: "level", level: 3 },
          },
          actions: ["open"],
        },
        {
          occurred_precision: "instant",
          id: "deal-1",
          band: "now",
          source: "deal_at_risk",
          category: "deals_at_risk",
          level: 3,
          consequence: "deal_slips_past_close",
          title: "Acme Expansion",
          overdue: true,
          because: [
            {
              kind: "material",
              value: { kind: "money", minor: 16010000, currency: "EUR" },
            },
            { kind: "quiet_days", value: { kind: "days", days: 83 } },
          ],
          above_next: {
            comparator: "deadline",
            mine: { kind: "date", date: "2026-08-26T00:00:00Z" },
            theirs: { kind: "date", date: "2026-09-28T00:00:00Z" },
          },
          actions: ["open"],
        },
        {
          occurred_precision: "instant",
          id: "task-1",
          band: "keep_momentum",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Confirm the workshop date",
          task_type: "reach_out",
          because: [{ kind: "due_today" }],
          actions: [],
          contact: {
            id: "01a05500-0000-7000-8000-0000000000c2",
            label: "Jonas Brandt",
            touch: {
              last_inbound_at: null,
              last_outbound_at: "2026-08-27T10:05:00Z",
            },
          },
        },
        {
          occurred_precision: "instant",
          id: "approval-1",
          band: "review",
          source: "approval",
          category: "decisions",
          level: 6,
          consequence: "data_drifts",
          title: "Add contact from mail",
          because: [{ kind: "routine" }],
          actions: ["decide"],
        },
      ],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// What is coming, under its own headings.
//
// The lane carries more than today: a run due tomorrow and one due later in the
// week each head themselves, so a reader can tell what they owe now from what
// is merely landing. Overdue and today's work stay under the band heading,
// which already says what they are.
export const WorkDueLater: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine"],
      summary: { urgent: 0, due: 2, lower_priority: 2, total: 4 },
      sources_unavailable: [],
      reach: [],
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: 0,
        revenue_currency: "EUR",
        buyer_replies: 0,
        prospecting: 0,
        review: 0,
        more_available: false,
      },
      counts: [
        { category: "tasks", considered: 4, shown: 4, more_available: false },
      ],
      bands: [{ band: "now", shown: 4 }],
      queue: [
        {
          occurred_precision: "instant",
          id: "overdue-1",
          band: "now",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Send the retrofit quote",
          task_type: "reach_out",
          due_at: "2026-08-30T16:00:00Z",
          overdue: true,
          due_group: "overdue",
          because: [],
          actions: ["complete"],
        },
        {
          occurred_precision: "instant",
          id: "today-1",
          band: "now",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Answer the Weber thread",
          task_type: "reply",
          due_at: "2026-08-31T16:00:00Z",
          overdue: false,
          due_group: "today",
          because: [],
          actions: ["complete"],
        },
        {
          occurred_precision: "instant",
          id: "tomorrow-1",
          band: "now",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Call the architect",
          task_type: "reach_out",
          due_at: "2026-09-01T10:00:00Z",
          overdue: false,
          due_group: "tomorrow",
          because: [],
          actions: ["complete"],
        },
        {
          occurred_precision: "instant",
          id: "week-1",
          band: "now",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Prepare the phase-two figures",
          task_type: "do",
          due_at: "2026-09-04T10:00:00Z",
          overdue: false,
          due_group: "this_week",
          because: [],
          actions: ["complete"],
        },
      ],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// The state the whole surface is built to reach. One line, and no card drawn
// to report a zero.
export const NothingWaiting: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine"],
      summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
      sources_unavailable: [],
      reach: [],
      // Nothing waiting: every figure honestly zero, and the money priced.
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: 0,
        revenue_currency: "EUR",
        buyer_replies: 0,
        prospecting: 0,
        review: 0,
        more_available: false,
      },
      // A genuinely clear day: nothing read, nothing counted, nothing hidden.
      counts: [],
      queue: [],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// A day the page could not read the whole of. The warning is the surface
// speaking about itself, and the clear line never prints beside it.
export const PartlyUnread: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine"],
      summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
      sources_unavailable: [{ source: "capture_health", reason: "failed" }],
      queue: [],
      reach: [],
      // Partly unread: the figures are floors, so the strip says so.
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: 42_000_00,
        revenue_currency: "EUR",
        buyer_replies: 2,
        prospecting: 1,
        review: 5,
        more_available: true,
      },
      // Nothing counted, because the source that would have filled the day is
      // the one that could not be read. The warning says so; the counts do not
      // pretend otherwise.
      counts: [],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// A lead's own morning, with the team above it.
//
// The board is the second question, which is why it is behind a disclosure: the
// lead's own day is still what they came for. Lena is carrying fourteen waiting
// customers to Marc's two, which is the reading the whole surface exists for —
// and the unassigned row under them is work nobody is looking at at all.
export const ALeadsDay: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine", "unassigned", "team", "all"],
      summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      sources_unavailable: [],
      reach: [],
      // A leads day: prospecting carries it, and nothing at risk could be priced.
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: null,
        buyer_replies: 1,
        prospecting: 9,
        review: 0,
        more_available: false,
      },
      counts: [
        { category: "tasks", considered: 1, shown: 1, more_available: false },
      ],
      queue: [
        {
          occurred_precision: "instant",
          id: "task-1",
          source: "task",
          category: "tasks",
          level: 4,
          consequence: "task_slips",
          title: "Confirm the workshop date",
          task_type: "reach_out",
          because: [{ kind: "due_today" }],
          actions: [],
        },
      ],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

async function pressTeam(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.click(await canvas.findByRole("button", { name: "Team" }));
  await canvas.findByRole("button", { name: "Team", pressed: true });
}

// The board reporting FLOORS rather than totals.
//
// A count read to its source's bound cannot say how much sits past it, so the
// line under the table says the figures are a floor. Without it a lead told
// "50" over a number that is really 50-or-more would not go looking, which is
// the one direction this surface must not get wrong.
export const ATeamBiggerThanTheBoardCanCount: Story = {
  play: async ({ canvasElement }) => {
    // state: the Team scope is chosen only by pressing its segment.
    await pressTeam(canvasElement);
  },
  render: () => {
    stubDay(
      {
        as_of: "2026-08-31T09:00:00Z",
        scope: "team",
        scope_options: ["mine", "unassigned", "team", "all"],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
        sources_unavailable: [],
        reach: [],
        // A team bigger than the board can count: every figure a floor.
        readings: {
          changed_since_brief: 0,
          revenue_at_risk_minor: 1_250_000_00,
          revenue_currency: "EUR",
          buyer_replies: 61,
          prospecting: 24,
          review: 140,
          more_available: true,
        },
        counts: [],
        queue: [],
      },
      { ...aLoadedTeam, truncated: true },
    );
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// A team's day with one teammate's weekly plan unread. Their commitments are
// unknown rather than absent, so the notice names them: "nothing due" and "not
// looked at" must not read alike.
export const ATeamPlanUnread: Story = {
  play: async ({ canvasElement }) => {
    // state: the Team scope is chosen only by pressing its segment.
    await pressTeam(canvasElement);
  },
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "team",
      scope_options: ["mine", "unassigned", "team", "all"],
      summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
      sources_unavailable: [],
      reach: [],
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: null,
        buyer_replies: 0,
        prospecting: 0,
        review: 0,
        more_available: false,
      },
      counts: [],
      queue: [],
      plan_coverage: {
        members: aLoadedTeam.members.map((member) => ({
          user_id: member.user_id,
          display_name: member.display_name,
          read: member.display_name !== "Marc Weber",
        })),
        truncated: false,
      },
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// A day of things that went wrong, each saying WHAT went wrong.
//
// The story worth looking at for this change: six system rows whose supporting
// line was on the wire all along and drawn for none of them. A rep reading
// "A mailbox stopped syncing" could not tell which mailbox, and "Automation
// failed" named neither the rule nor the reason.
//
// The group row is the other half. Its `cause` is the identity twelve failures
// were folded on and reads like one; the sentence is written from `label`, so
// the row says which rule broke rather than "automation_run:01a0… failed 12
// times".
export const WhatWentWrong: Story = {
  render: () => {
    stubDay({
      as_of: "2026-08-31T09:00:00Z",
      scope: "mine",
      scope_options: ["mine"],
      summary: { urgent: 0, due: 2, lower_priority: 4, total: 6 },
      sources_unavailable: [],
      reach: [],
      readings: {
        changed_since_brief: 0,
        revenue_at_risk_minor: 0,
        revenue_currency: "EUR",
        buyer_replies: 0,
        prospecting: 0,
        review: 0,
        more_available: false,
      },
      counts: [],
      queue: [
        {
          occurred_precision: "instant",
          id: "b1",
          source: "bounce",
          category: "customer_waiting",
          level: 3,
          consequence: "buyer_waits",
          title: "Your quote never arrived",
          detail: "The address does not exist at that domain.",
          because: [],
          actions: [],
        },
        {
          occurred_precision: "instant",
          id: "u1",
          source: "undelivered",
          category: "customer_waiting",
          level: 3,
          consequence: "buyer_waits",
          title: "A message never left",
          detail: "Held: the recipient has not consented to marketing mail.",
          because: [],
          actions: [],
        },
        {
          occurred_precision: "instant",
          id: "g1",
          source: "automation_run",
          category: "system",
          level: 6,
          consequence: "data_drifts",
          because: [],
          actions: [],
          batch: {
            key: "system_incident",
            count: 12,
            cause: "automation_run:01a05500-0000-7000-8000-0000000000a1",
            label: "Notify sales on a new lead",
          },
        },
        {
          occurred_precision: "instant",
          id: "c1",
          source: "capture_health",
          category: "system",
          level: 6,
          consequence: "data_drifts",
          kind: "disconnected",
          title: "A mailbox stopped syncing",
          detail: "lena.fischer@margince.test",
          because: [],
          actions: [],
        },
        // An undecided domain, which is a JUDGEMENT rather than a broken pipe:
        // it sits with the decisions, and the domain itself is the title
        // because that name is the whole of what the reader recognises.
        {
          occurred_precision: "instant",
          id: "mckinsey.com",
          source: "domain_question",
          category: "decisions",
          level: 6,
          consequence: "data_drifts",
          title: "mckinsey.com",
          detail:
            "Nothing on the site named a company, and the sender's name did not explain the domain.",
          because: [],
          actions: ["keep", "discard"],
        },
        {
          occurred_precision: "instant",
          id: "w1",
          source: "ai_work_health",
          category: "system",
          level: 6,
          consequence: "data_drifts",
          title: "A recap did not generate",
          detail: "Acme Renewal",
          because: [],
          actions: [],
        },
        {
          occurred_precision: "instant",
          id: "i1",
          source: "introduction_request",
          category: "decisions",
          level: 5,
          consequence: "work_blocked",
          title: "Katrin asked for an introduction",
          detail: "They asked to be introduced to the buyer at Turbinenbau.",
          because: [],
          actions: [],
        },
      ],
    });
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// A day with more behind the page, split across both panels.
//
// The header states the two halves the panels hold, and the way to the rest of
// the day stands below BOTH of them: the next page's rows land in whichever
// panel their destination names, so a control inside one of them would describe
// itself wrongly.
function aDayWithMore(): Worklist {
  return {
    as_of: "2026-08-31T09:00:00Z",
    scope: "mine",
    scope_options: ["mine"],
    summary: {
      urgent: 1,
      due: 0,
      lower_priority: 11,
      total: 12,
      buckets: { urgent: 1, due_today: 0, planned: 6, review: 5 },
    },
    sources_unavailable: [],
    reach: [],
    readings: {
      changed_since_brief: 0,
      revenue_at_risk_minor: 0,
      revenue_currency: "EUR",
      buyer_replies: 1,
      prospecting: 0,
      review: 5,
      more_available: false,
    },
    counts: [],
    next_cursor: "page-2",
    queue: [
      {
        occurred_precision: "instant",
        id: "waiting-1",
        source: "customer_waiting",
        category: "customer_waiting",
        destination: "today",
        level: 1,
        consequence: "buyer_waits",
        title: "Re: pricing for the retrofit",
        because: [{ kind: "buyer_wrote_last" }],
        actions: [],
      },
      {
        occurred_precision: "instant",
        id: "pair-1",
        source: "dedupe_candidate",
        category: "decisions",
        destination: "review",
        level: 6,
        consequence: "data_drifts",
        title: "Two records for one company",
        because: [],
        actions: [],
      },
    ],
  };
}

export const MoreOfTheDay: Story = {
  render: () => {
    stubDay(aDayWithMore());
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};

// The same day at 390px, where the button and the caption beside it wrap.
export const MoreOfTheDayPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    stubDay(aDayWithMore());
    return (
      <StoryProviders>
        <WorklistScreen />
      </StoryProviders>
    );
  },
};
