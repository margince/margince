// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { briefReady } from "../../components/meetingbrief/fixtures";
import { calendarDay } from "../../format/calendarday";
import { UTC_ZONE } from "../../format/timezone";
import { en } from "../../i18n/en";
import {
  type Approval,
  bundle,
  deal,
  deals,
  decisionRow,
  firstWeek,
  lapsed,
  meetingRow,
  narratedWeek,
  noMarginceChanges,
  pipelineRows,
  quietRun,
  ranked,
  readingsDay,
  report,
  singles,
  taskRow,
  WEEK_START,
  type WeeklyReview,
  type Worklist,
  waitingEmailRow,
  wholeDecisions,
  wholeMeetings,
} from "../../testing/brief.fixtures";
import {
  expectDialPlacement,
  expectReportFillsPane,
  expectTodayHeadRow,
} from "../../testing/briefheadchecks";
import { commitmentProposal } from "../../testing/magic.approval.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import {
  automaticDateReceipt,
  automaticStageReceipt,
} from "../../testing/worklist.receiptreview.fixtures";
import type { WorklistItem } from "../worklist/worklist.queries";
import { BriefScreen } from "./brief";
import type { Deal } from "./brief.queries";

// Decisions share the ranked agenda. Their full proposal opens in the same
// review drawer used by the worklist, and accepting one refreshes the agenda.
// Fixed fixtures keep both themes and the expired state reproducible.

type Frame = {
  /** Proposals available to the agenda and its review drawers. */
  approvals: Approval[];
  /** The week just gone, or null for the 204 a rep sees before their first
   *  full week. Its two null-narrative states are the ones worth a screenshot:
   *  a week nobody narrated, and a week a pass found unremarkable. */
  weekly?: WeeklyReview | null;
  /** What the pipeline report answers. A refusal is a state of its own. */
  pipeline?: () => Response;
  /** The morning as the worklist answers it. Stated rather than left to the
   *  stub's fallback, because the fallback is a LIST page — `{data, page}` —
   *  and `/worklist` answers a `Worklist`, whose `queue` the walk reads to
   *  decide whether to ask for a second page. A fallback of the wrong envelope
   *  therefore did not render an empty Brief, it crashed every frame in this
   *  file on `queue.length` of undefined. */
  day?: Worklist;
  /** Extra routes a frame's own play() needs. */
  extra?: RouteMap;
};

// Home judges its own completeness from the overnight receipt, so the list
// fallback's envelope would crash every frame.
const quietNight = {
  as_of: "2026-09-13T08:00:00Z",
  since: "2026-09-12T08:00:00Z",
  done: [],
  needs_you: [],
  could_not_complete: [],
  watching: [],
  totals: { done: 0, needs_you: 0, could_not_complete: 0, watching: 0 },
  not_shown: [],
  sources_unavailable: [],
};

function brief({
  approvals,
  weekly = narratedWeek,
  pipeline = () => report(pipelineRows),
  day,
  extra = {},
}: Frame) {
  return () => {
    const decided = new Set<string>();
    const approvalRoutes: RouteMap = {};
    for (const approval of approvals) {
      approvalRoutes[`GET /approvals/${approval.id}`] = () =>
        jsonResponse(approval);
      approvalRoutes[`POST /approvals/${approval.id}/approve`] = () => {
        decided.add(approval.id);
        return jsonResponse({ ...approval, status: "approved" });
      };
    }
    const morning = () => {
      if (day) return day;
      const pending = approvals.filter((approval) => !decided.has(approval.id));
      const decisions = pending.map((approval) => ({
        ...decisionRow(approval.id, approval.kind === "send_email"),
        kind: approval.kind,
        title: approval.summary ?? approval.kind,
        due_at: approval.expires_at ?? undefined,
      }));
      return readingsDay(
        { review: pending.length },
        [...decisions, ...readingsDay().queue],
        [wholeDecisions(pending.length), wholeMeetings(2)],
      );
    };
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /approvals": () =>
        jsonResponse({
          data: approvals.filter(
            (approval) => approval.bundle_id && !decided.has(approval.id),
          ),
          page: { next_cursor: null, has_more: false },
        }),
      ...approvalRoutes,
      "GET /weekly-reviews": () => jsonResponse(ARCHIVE),
      "GET /weekly-reviews/latest": () =>
        weekly ? jsonResponse(weekly) : new Response(null, { status: 204 }),
      ...openDealRoutes(deals),
      "GET /companies/company-nordwind": () =>
        jsonResponse({
          id: "company-nordwind",
          display_name: "Nordwind Logistik",
        }),
      "GET /companies/company-acme": () =>
        jsonResponse({
          id: "company-acme",
          display_name: "Acme Fördertechnik",
        }),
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
      // The screen reads this before it draws anything: the team toggle, the
      // coverage line and the readings strip are all cuts of this one answer.
      "GET /worklist": () => jsonResponse(morning()),
      "GET /worklist/handled": () =>
        jsonResponse({
          as_of: morning().as_of,
          receipts: [],
          truncated: false,
        }),
      "POST /reports/deals-by-stage": () => pipeline(),
      "GET /magic": () => jsonResponse(quietNight),
      // No stored run yet. `items` is required on a run, so the fallback list
      // page would crash the deal-suggestions opener, which counts them.
      "GET /brief": () => new Response(null, { status: 204 }),
      "GET /deal-corrections/pending": () => jsonResponse(noMarginceChanges),
      // The plan's week is required by the contract, which the fallback list
      // page lacks.
      "GET /weekly-plans/current": () =>
        jsonResponse({
          id: "01a00000-0000-7000-8000-0000000000c1",
          local_week_start: WEEK_START,
          status: "open",
          commitments: [],
        }),
      ...extra,
    });
    return (
      <StoryProviders>
        <BriefScreen />
      </StoryProviders>
    );
  };
}

// The open deals row reads the owner's deals, the stage names and the company
// names, each once. Shared by every story that draws the morning.
const openDealRoutes = (named: Deal[]) => ({
  "GET /deals": () =>
    jsonResponse({ data: named, page: { next_cursor: null } }),
  "GET /pipelines": () =>
    jsonResponse({
      data: [
        {
          id: "018f3a1b-0000-7000-8000-00000000p001",
          name: "Sales",
          is_default: true,
          stages: [
            ["s01", "Qualify", 1],
            ["s02", "Proposal", 2],
            ["s03", "Negotiation", 3],
            ["s04", "Contract", 4],
          ].map(([id, name, position]) => ({
            id: `018f3a1b-0000-7000-8000-000000000${id}`,
            name,
            semantic: "open",
            position,
          })),
        },
      ],
      page: { next_cursor: null },
    }),
  "GET /records/references": () =>
    jsonResponse({
      data: [
        { id: "company-nordwind", name: "Nordwind Logistik", archived: false },
        { id: "company-acme", name: "Acme Fördertechnik", archived: false },
      ],
    }),
});

const meta: Meta<typeof BriefScreen> = {
  parameters: { layout: "fullscreen" },
  title: "Shell/Home/Page",
  component: BriefScreen,
};
export default meta;
type Story = StoryObj<typeof BriefScreen>;

export const DecisionsInToday: Story = {
  render: brief({ approvals: [...singles, ...bundle] }),
};

// A decision the day's cards do not show joins them as one more card.
export const WaitingApprovalCard: Story = {
  render: brief({
    approvals: [],
    extra: {
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /magic": () =>
        jsonResponse({
          ...quietNight,
          needs_you: [commitmentProposal],
          totals: { ...quietNight.totals, needs_you: 1 },
        }),
    },
  }),
};

export const WaitingApprovalCardDark: Story = {
  ...WaitingApprovalCard,
  globals: { theme: "dark" },
};

export const OneDecision: Story = {
  render: brief({ approvals: singles.slice(1, 2) }),
};

async function openDecision(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.click(await canvas.findByRole("button", { name: "Decide" }));
  return within(
    await within(canvasElement.ownerDocument.body).findByRole("dialog", {
      name: en["worklist.decision.title"],
    }),
  );
}

export const DecisionOpened: Story = {
  render: brief({ approvals: singles.slice(1, 2) }),
  play: async ({ canvasElement }) => {
    // state: the decision opens in a drawer from the "Decide" button, which no arg presses
    const drawer = await openDecision(canvasElement);
    await drawer.findByRole("button", { name: en["brief.approval.approve"] });
  },
};

export const DecisionApproved: Story = {
  render: brief({ approvals: singles.slice(1, 2) }),
  play: async ({ canvasElement }) => {
    // state: the decision is approved from its drawer, and the write only answers a press
    const drawer = await openDecision(canvasElement);
    await userEvent.click(
      await drawer.findByRole("button", { name: en["brief.approval.approve"] }),
    );
    await waitFor(() =>
      expect(
        within(canvasElement).queryByRole("button", { name: "Decide" }),
      ).toBeNull(),
    );
  },
};

export const NoDecisions: Story = {
  render: brief({ approvals: [] }),
};

export const ExpiredDecision: Story = {
  render: brief({ approvals: [lapsed] }),
};

// ── The rail ────────────────────────────────────────────────────────────────

// One read refused while the other four load. The pipeline says its figure
// could not be loaded, and the rest of the page is untouched.
/** The week was measured but has no narration. The panel says the sentence
 *  is missing, so the reader does not conclude there was nothing to say. */
export const WeeklyWithoutItsSentence: Story = {
  render: brief({
    approvals: [],
    weekly: { ...narratedWeek, narrative: null, narrated_at: null },
  }),
};

/** A pass that ran and found the week unremarkable. No sentence and no notice
 *  — the stamp is what makes this different from the state above. */
export const WeeklyQuietlyNarrated: Story = {
  render: brief({
    approvals: [],
    weekly: { ...narratedWeek, narrative: null },
  }),
};

export const OnePanelRefused: Story = {
  render: brief({
    approvals: [...singles],
    pipeline: () =>
      jsonResponse(
        { title: "Forbidden", status: 403, code: "permission_denied" },
        403,
      ),
  }),
};

/** The receipt of recent changes refused: Done for you says so once, with
 *  Retry, and no second section repeats it. */
export const RecentChangesDidNotLoad: Story = {
  render: brief({
    approvals: [...singles],
    extra: {
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /magic": () =>
        jsonResponse({ title: "Server Error", status: 500 }, 500),
    },
  }),
};

// The figures arrived, but a field mask kept rows out of them. Saying so keeps
// a partial answer from reading as a wrong one.
export const PipelinePartial: Story = {
  render: brief({
    approvals: [],
    pipeline: () => report(pipelineRows, 4),
  }),
};

const promise = taskRow(
  "promise",
  "Prepare a comparison showing two products and both translation options.",
);
const otherPromise = {
  ...taskRow(
    "other-promise",
    "Prepare the revised comparison sheet for the same customer.",
  ),
  due_at: "2026-09-11T21:59:59Z",
};
// The row in hand is a customer's message: who wrote, when, the subject and
// their words, with the verbs under them. A press on a queued row swaps it in.
const SixPrioritiesDay = readingsDay({}, [
  waitingEmailRow(),
  promise,
  otherPromise,
  ...[1, 2, 3, 4].map((n) =>
    taskRow(`followup-${n}`, `Follow up on customer commitment ${n}`),
  ),
]);
export const SixPriorities: Story = {
  render: brief({ approvals: [], day: SixPrioritiesDay }),
};
const sonyaMessage = {
  id: "mail-sonya",
  lifecycle: "delivered",
  version: 1,
  occurred_at: "2026-09-03T16:46:00Z",
  summary: waitingEmailRow().email_summary,
  body: "Hey Josh — let's meet next Tues instead of Monday. You're going to be talking to the team about the rollout?",
  from: [],
  to: [],
  cc: [],
  bcc: [],
  bcc_withheld: false,
  attachments: [],
  links: [],
  thread: { members: [], next_cursor: null },
  can_reply: false,
  can_forward: true,
  can_relink: false,
  access: {
    content_state: "available",
    display_status: "team",
    audience: "workspace",
    can_change: false,
    change_mode: "none",
  },
};
// A row that is not an activity opens its details in the drawer beside the
// queue; its close is the way back to Focus.
export const RowDetailsOpen: Story = {
  render: brief({
    approvals: [],
    day: SixPrioritiesDay,
    // The first row is Sonya's waiting message, so its details read it.
    extra: {
      "GET /activities/mail-sonya/email-presentation": () =>
        jsonResponse(sonyaMessage),
    },
  }),
  play: async ({ canvasElement }) => {
    // state: the row's details open from its context button, which no arg presses
    const [context] = await within(canvasElement).findAllByRole("button", {
      name: en["brief.focus.context"],
    });
    if (!context) {
      throw new Error("Focus shows no context button to open");
    }
    await userEvent.click(context);
    await within(document.body).findByRole("dialog", {
      name: /Meet next Tues/,
    });
  },
};
export const TaskEvidence: Story = {
  render: brief({
    approvals: [],
    day: readingsDay({}, [promise, otherPromise]),
    extra: {
      "GET /activities/promise": () =>
        jsonResponse({
          id: "promise",
          kind: "task",
          subject: promise.title,
          body: "Original commitment from the first meeting: prepare both translation variants by 9 September. A later meeting may record a separate deadline; confirm which commitment remains before closing either task.",
          occurred_at: "2026-09-07T10:00:00Z",
          version: 1,
          is_done: false,
        }),
    },
  }),
  play: async ({ canvasElement }) => {
    // state: the task's evidence opens from its context button, which no arg presses
    const [context] = await within(canvasElement).findAllByRole("button", {
      name: en["brief.focus.context"],
    });
    if (!context) {
      throw new Error("Focus shows no context button to open");
    }
    await userEvent.click(context);
    await within(document.body).findByText(
      /Original commitment from the first meeting/,
    );
  },
};
export const SixPrioritiesPhone: Story = {
  ...SixPriorities,
  tags: ["uat-phone"],
};

const dealID = "01a00000-0000-7000-8000-000000000011";
const conversationID = "01a00000-0000-7000-8000-000000000014";
const inesID = "01a00000-0000-7000-8000-000000000017";
const workingMorningRows: WorklistItem[] = [
  ...Array.from(
    { length: 6 },
    (_, index): WorklistItem => ({
      ...taskRow(
        `task-${index}`,
        index === 0
          ? "Prepare the comparison of both product demonstrations for the customer"
          : `Follow up on the agreed next step ${index}`,
      ),
      due_at: "2026-09-10T08:30:00Z",
      overdue: true,
      urgent: true,
      subject: { type: "deal", id: dealID, label: "PIM Rollout phase 2" },
      // The second asks for a mail, so its row offers Email beside Done.
      ...(index === 1 ? { task_type: "reach_out" as const } : {}),
    }),
  ),
  {
    occurred_precision: "instant",
    id: conversationID,
    source: "customer_waiting",
    category: "customer_waiting",
    level: 2,
    consequence: "buyer_waits",
    title: "PIM Rollout phase 2",
    detail: "Could you send the updated implementation schedule?",
    urgent: true,
    because: [],
    actions: ["open"],
    subject: { type: "deal", id: dealID, label: "PIM Rollout phase 2" },
    move: { action: "draft_reply", activity_id: conversationID },
  },
  {
    occurred_precision: "instant",
    id: "risk-one",
    source: "deal_at_risk",
    category: "deals_at_risk",
    level: 4,
    consequence: "deal_drifts",
    title: "Northstar renewal",
    because: [{ kind: "quiet_days", value: { kind: "days", days: 21 } }],
    actions: ["open"],
    deal: {
      amount_minor: 8_900_000,
      currency: "EUR",
      quiet_days: 21,
      expected_close_date: "2026-09-27",
    },
    subject: {
      type: "deal",
      id: "01a00000-0000-7000-8000-000000000015",
      label: "Northstar renewal",
    },
    verdict: {
      source: "deal_status",
      standing: "drifting",
      line: "The buyer has not answered the proposal. Agree a next step before the forecast date.",
      as_of: "2026-09-13T08:00:00Z",
    },
  },
  {
    occurred_precision: "instant",
    id: "lead-one",
    source: "lead_response",
    category: "leads",
    level: 5,
    consequence: "buyer_waits",
    title: "Kirsten Vogel asked about pricing",
    because: [],
    actions: ["open"],
    subject: {
      type: "lead",
      id: "01a00000-0000-7000-8000-000000000016",
      label: "Kirsten Vogel",
    },
  },
];

/** The working morning, with `meetings` added to the day the rail reads. */
function workingMorning(meetings: WorklistItem[]) {
  return () => {
    const day = readingsDay(
      {
        prospecting: 1,
        buyer_replies: 1,
        review: 0,
        revenue_at_risk_minor: 8_900_000,
        revenue_currency: "EUR",
      },
      [...workingMorningRows, ...meetings],
      // The Worklist holds more than Home draws, as a working day does.
      [
        {
          category: "tasks",
          considered: 11,
          shown: 6,
          more_available: false,
          total: 11,
        },
        {
          category: "customer_waiting",
          considered: 1,
          shown: 1,
          more_available: false,
          total: 1,
        },
      ],
      {
        urgent: 7,
        due: 6,
        buckets: { urgent: 3, due_today: 4, planned: 5, review: 1 },
      },
    );
    stubWithSession(
      {
        "GET /worklist": () =>
          jsonResponse({ ...day, as_of: "2026-09-13T08:00:00Z" }),
        "GET /brief": () =>
          jsonResponse({ ...ranked, generated_at: "2026-09-13T05:30:00Z" }),
        "GET /magic": () => jsonResponse(quietNight),
        "GET /deal-corrections/pending": () => jsonResponse(noMarginceChanges),
        "GET /worklist/handled": () =>
          jsonResponse({
            as_of: day.as_of,
            receipts: [automaticDateReceipt, automaticStageReceipt],
            truncated: false,
          }),
        [`GET /deals/${dealID}`]: () =>
          jsonResponse({ id: dealID, name: "PIM Rollout phase 2" }),
        // The model's reason for the task in hand, from its own records.
        "GET /activities/task-0/task-explanation": () =>
          jsonResponse({
            task_id: "task-0",
            generated_at: "2026-09-13T05:30:00Z",
            generated_by: "model",
            sentences: [
              {
                text: "Ines Nordwind asked for both demos side by side before her board meets on Thursday.",
                nature: "fact",
                evidence: [{ entity_type: "activity", entity_id: "task-0" }],
              },
              {
                text: "Without it, the €62,000 rollout waits another month.",
                nature: "assessment",
                evidence: [{ entity_type: "deal", entity_id: dealID }],
              },
            ],
          }),
        "GET /activities/task-1": () =>
          jsonResponse({
            id: "task-1",
            kind: "task",
            subject: "Follow up on the agreed next step 1",
            occurred_at: "2026-09-08T09:00:00Z",
            is_done: false,
            task_type: "reach_out",
            links: [{ entity_type: "contact", entity_id: inesID }],
            email_target: { entity_type: "contact", entity_id: inesID },
          }),
        [`GET /contacts/${inesID}`]: () =>
          jsonResponse({
            id: inesID,
            full_name: "Ines Nordwind",
            primary_email: "ines@nordwind.example",
          }),
        // The brief Prepare for meeting has Margince write.
        "GET /activities/meet-next/meeting-brief": () =>
          jsonResponse(briefReady),
        "POST /reports/deals-by-stage": () =>
          jsonResponse({ rows: [], columns: [] }),
        ...openDealRoutes([
          deal(dealID, "PIM Rollout phase 2", {
            amount_minor: 6_200_000,
            company_id: "company-acme",
          }),
          ...deals,
        ]),
      },
      { deal: ["read", "update"], activity: ["read", "create", "update"] },
    );
    return (
      <StoryProviders>
        <BriefScreen />
      </StoryProviders>
    );
  };
}

export const WorkingMorning: Story = { render: workingMorning([]) };

// A card in the Worklist drawer opens its task anywhere a pointer lands on it,
// and a typed task offers its own step beside Done.
export const WorklistCardOpensDetails: Story = {
  render: workingMorning([]),
  play: async ({ canvasElement }) => {
    // browser: layout, the title's reach covers the card's empty space
    const page = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await page.findByRole("button", {
        name: new RegExp(en["brief.queue.show"]),
      }),
    );
    const name = "Follow up on the agreed next step 1";
    const title = await page.findByRole("button", { name, exact: true });
    const card = title.closest(".worklist-row");
    if (!card) throw new Error("the task's title sits outside its card");
    await page.findByRole("link", { name: en["record.verb.email"] });
    const box = card.getBoundingClientRect();
    const landed = canvasElement.ownerDocument.elementFromPoint(
      box.left + box.width / 2,
      box.bottom - 8,
    );
    await expect(landed).toBe(title);
    await userEvent.click(title);
    await page.findByRole("heading", { name });
  },
};

// Four external meetings ahead on the day the page is read. The rail lists them
// by start, each naming its account and contacts, and none is cut at the bottom.
// The next one says how soon it starts and offers the way into its brief.
export const MorningWithMeetings: Story = {
  render: workingMorning([
    {
      ...meetingRow("meet-next", false, "2026-09-13T09:00:00Z"),
      title: "Nordwind onboarding",
      with_contact: "01a00000-0000-7000-8000-000000000017",
      move: { action: "open_meeting_brief", activity_id: "meet-next" },
      room: {
        participants: [
          {
            contact_id: "01a00000-0000-7000-8000-000000000017",
            full_name: "Ines Nordwind",
          },
        ],
      },
    },
    {
      ...meetingRow("meet-later", true, "2026-09-13T12:00:00Z"),
      title: "Helio pricing call",
      room: {
        participants: [
          {
            contact_id: "01a00000-0000-7000-8000-000000000021",
            full_name: "Tomas Helio",
          },
          {
            contact_id: "01a00000-0000-7000-8000-000000000022",
            full_name: "Mia Sander",
          },
        ],
        participants_more: 2,
      },
    },
    {
      ...meetingRow("meet-afternoon", false, "2026-09-13T14:30:00Z"),
      title: "Quarterly review",
      room: {
        participants: [],
        other_participants: [{ kind: "address", name: "cfo@weber.example" }],
      },
    },
    {
      ...meetingRow("meet-last", false, "2026-09-13T16:00:00Z"),
      title: "Contract walk-through",
      room: {
        participants: [
          {
            contact_id: "01a00000-0000-7000-8000-000000000031",
            full_name: "Lena Hartmann",
          },
        ],
      },
    },
  ]),
};

// ── The panes ───────────────────────────────────────────────────────────────

// The work and the rail each on one pane, folded into one column on a phone.
export const TodayPhone: Story = {
  render: brief({ approvals: [...singles] }),
  tags: ["uat-phone"],
};

export const TodayDark: Story = {
  globals: { theme: "dark" },
  render: brief({ approvals: [...singles] }),
  play: async ({ canvasElement }) => {
    // browser: layout, the view dial heads the top row, above the day's card
    await expectTodayHeadRow(canvasElement);
  },
};

function onWeekly() {
  const prior = globalThis.location.hash;
  globalThis.location.hash = "#/home?view=weekly";
  return () => {
    globalThis.location.hash = prior;
  };
}

// Eight weeks of reports, newest first, each with what it won.
const ARCHIVE = (() => {
  const won = [3, 1, 2, 0, 1, 4, 1, 2];
  const weeks = won.map((_, back) =>
    // Read in UTC from a UTC noon, so no reader's zone moves the date.
    calendarDay(
      new Date(Date.parse(`${WEEK_START}T12:00:00Z`) - back * 7 * 864e5),
      UTC_ZONE,
    ),
  );
  return {
    weeks,
    entries: weeks.map((week, at) => ({ week, deals_won: won[at] ?? 0 })),
  };
})();

export const Week: Story = {
  beforeEach: onWeekly,
  render: brief({ approvals: [] }),
  play: async ({ canvasElement }) => {
    // browser: layout, the report fills its pane and the dial ends the head's last line
    await expectReportFillsPane(canvasElement);
    await expectDialPlacement(canvasElement);
  },
};

export const WeekPhone: Story = {
  ...Week,
  tags: ["uat-phone"],
};

// The head's facts line ends on the agent's badge, then the dial.
export const TodayBriefed: Story = {
  render: brief({
    approvals: [...singles],
    extra: { "GET /brief": () => jsonResponse(quietRun) },
  }),
  play: async ({ canvasElement }) => {
    // browser: layout, the view dial heads the top row, above the day's card
    await expectTodayHeadRow(canvasElement);
  },
};

export const TodayBriefedPhone: Story = {
  ...TodayBriefed,
  tags: ["uat-phone"],
};

// A week nobody narrated: its frozen time and counted sentence share the dial's
// line. The stepper ends the line over the week's days.
export const WeekCounted: Story = {
  beforeEach: onWeekly,
  render: brief({
    approvals: [],
    weekly: firstWeek,
    extra: {
      "GET /weekly-reviews": () =>
        jsonResponse({ weeks: [WEEK_START, "2026-06-22"] }),
    },
  }),
  play: Week.play,
};

export const WeekCountedPhone: Story = {
  ...WeekCounted,
  tags: ["uat-phone"],
};

export const WeekNotWrittenYet: Story = {
  beforeEach: onWeekly,
  render: brief({ approvals: [], weekly: null }),
};
