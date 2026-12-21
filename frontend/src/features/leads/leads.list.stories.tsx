// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, within } from "storybook/test";
import type { components } from "../../api/schema";
import { buyerReview } from "../../testing/leadreview.fixture";
import { playOpenView } from "../../testing/listview.play";
import { WRITES_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadsScreen } from "./leads.list";

type Lead = components["schemas"]["Lead"];

// Which leads a reader opens on follows the role. So a manager and a rep are
// separate stories with their own `/me`, not one story with a control pressed.

function lead(overrides: Partial<Lead> = {}): Lead {
  return {
    id: "l-1",
    full_name: "Jonas Petersen",
    email: "jonas.petersen@brandt-automotive.example",
    title: "Head of Procurement",
    company_name: "Brandt Automotive GmbH",
    status: "new",
    score: 72,
    score_reason: "engagement",
    owner_id: "u-lena",
    sla_state: "within_target",
    source: "manual",
    captured_by: "u-me",
    version: 1,
    created_at: "2026-08-20T09:00:00Z",
    updated_at: "2026-08-24T11:00:00Z",
    ...overrides,
  };
}

const ROSTER = {
  data: [
    { id: "u-me", display_name: "Ada Ops", kind: "user" },
    { id: "u-lena", display_name: "Lena Fischer", kind: "user" },
  ],
  page: { next_cursor: null },
};

// Hoisted, since a literal default is a fresh object on every call.
const MANAGER: { roles?: string[]; seat?: "full" | "read" } = {
  roles: ["manager"],
};

function leads(
  rows: Lead[],
  identity: { roles?: string[]; seat?: "full" | "read" } = MANAGER,
  startCreating = false,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(
        rows.some((row) => row.suggest_deal)
          ? WRITES_RECORDS
          : { lead: ["read", "update", "create"] },
        identity,
      ),
      "GET /leads": () =>
        jsonResponse({ data: rows, page: { next_cursor: null } }),
      "GET /leads/settings": () =>
        jsonResponse({ first_response_enabled: true }),
      "GET /users": () => jsonResponse(ROSTER),
    });
    return (
      <StoryProviders>
        <LeadsScreen startCreating={startCreating} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof LeadsScreen> = {
  title: "Records/Leads/Queue",
  component: LeadsScreen,
};
export default meta;
type Story = StoryObj<typeof LeadsScreen>;

/** A manager's queue: every lead, whoever owns it. */
export const ManagerOpensOnAll: Story = {
  render: leads([
    lead(),
    lead({
      id: "l-2",
      full_name: "Marta Alvarez",
      company_name: "Voss Logistics",
      status: "contacted",
      score: 58,
      sla_state: "breached",
    }),
    lead({
      id: "l-3",
      full_name: "Tobias Krause",
      company_name: "Sindelfingen Werke",
      status: "engaged",
      score: 91,
      owner_id: "u-me",
    }),
  ]),
};

/** A rep's queue: their own leads. Same screen, a different answer from
 *  `/me` — the segregation is a rule about the seat, not a saved filter. */
export const RepOpensOnTheirOwn: Story = {
  render: leads([lead({ owner_id: "u-me" })], { roles: ["rep"] }),
};

/** Nobody has routed a lead here yet. An empty queue is a real state and says
 *  so, rather than drawing a table with no rows. */
export const BuyerAndVendor: Story = {
  render: leads([
    lead(buyerReview),
    lead({
      id: "l-2",
      full_name: "Lena Klein",
      email: "lena@example.test",
      lead_intent: "vendor",
      assessment_status: "review",
      assessment_reason: "The sender offers training.",
    }),
  ]),
};
export const EmptyQueue: Story = { render: leads([]) };

/** `#/leads/new`: the queue with its create form open, as `C` opens it. */
export const CreateFormOpen: Story = {
  render: leads([lead()], MANAGER, true),
  play: async () => {
    // state: the create dialog opens from the address
    await screen.findByRole("dialog", { name: "New lead" });
  },
};

export const InquiriesAndProspects: Story = {
  render: leads([
    lead({
      source: "webform",
      lead_flow: "inbound",
      score: 20,
      reply_due: true,
      assessment_status: "review",
    }),
    lead({
      id: "l-2",
      full_name: "Marta Alvarez",
      source: "import",
      lead_flow: "outbound",
      score: 15,
    }),
  ]),
};

/** Four-digit scores: the width at which de-DE first groups, read down one
 *  column. */
export const HighScores: Story = {
  render: leads([
    lead({ score: 1204 }),
    lead({ id: "l-2", full_name: "Marta Alvarez", score: 48_213 }),
    lead({ id: "l-3", full_name: "Tobias Krause", score: 991 }),
  ]),
};

/** The same queue in German — the score column and the longer status words. */
export const HighScoresGerman: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }, { roles: ["manager"] }),
      "GET /leads": () =>
        jsonResponse({
          data: [lead({ score: 1204 }), lead({ id: "l-2", score: 48_213 })],
          page: { next_cursor: null },
        }),
      "GET /leads/settings": () =>
        jsonResponse({ first_response_enabled: true }),
      "GET /users": () => jsonResponse(ROSTER),
    });
    return (
      <StoryProviders locale="de">
        <LeadsScreen />
      </StoryProviders>
    );
  },
};

/** A score overridden by hand says so, so a rep's figure never reads as the
 *  model's. */
export const OverriddenScore: Story = {
  render: leads([
    lead({
      score: 95,
      score_computed: 41,
      score_override_reason:
        "Met at the trade fair; budget confirmed verbally.",
    }),
  ]),
};

/** A read-only seat: the rows are there and the verbs are not. */
export const ReadOnly: Story = {
  render: leads([lead()], { roles: ["rep"], seat: "read" }),
};

/** Long content: a name and a company that cannot share a line at any width. */
export const LongNames: Story = {
  render: leads([
    lead({
      full_name: "Marta Alvarez de Sotomayor-Whitfield",
      title: "Interim Head of Group Procurement and Supplier Development",
      company_name:
        "Sindelfingen Werke für Fahrzeugtechnik und Systemintegration GmbH & Co. KG",
    }),
  ]),
};

/**
 * A lead linked to a company this seat may not read reads hidden, as no typed
 * name stands in. A lead that names no company reads not set.
 */
export const CompanyHidden: Story = {
  render: leads([
    lead({ company_id: "o-hidden", company_name: null }),
    lead({ id: "l-2", full_name: "Mira Hoang", company_name: null }),
  ]),
};

// A worked lead, one under review with a task and no score yet, and one known
// only by its address with nothing on it yet.
const phoneQueue = [
  lead({
    status: "engaged",
    sla_state: "breached",
    next_task_subject: "Send the price sheet",
    next_task_due_at: "2026-09-03T09:00:00Z",
    open_task_count: 2,
  }),
  lead({
    id: "l-3",
    full_name: "Marta Alvarez",
    company_name: "Voss Logistics",
    score: 0,
    score_reason: null,
    assessment_status: "review",
    next_task_subject: "Follow up with the new lead",
  }),
  lead({
    id: "l-2",
    full_name: null,
    email: "fleet@voss-logistics.example",
    company_name: null,
    status: "new",
  }),
];

/** Each name leads with the lead's monogram, an address standing in for a missing name. */
export const Monograms: Story = {
  render: leads(phoneQueue),
  play: async ({ canvasElement }) => {
    // state: the rows arrive from the stubbed read
    await within(canvasElement).findByText("Jonas Petersen");
  },
};

/** At 390px line one ends in the score, or in nothing when no signal stands
 *  behind it. Under it, as words: the company, status, assessment and signal,
 *  each only when there is one, with a dot only between two. */
export const Phone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: leads(phoneQueue),
  play: async ({ canvasElement }) => {
    // state: the rows arrive from the stubbed read
    await within(canvasElement).findByText("Jonas Petersen");
  },
};

/** The read in flight: placeholder rows under a toolbar that is already
 *  usable, rather than an empty grid that reads as "no leads". */
export const Loading: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }, { roles: ["manager"] }),
      // Never settles, which is the state this story is about. Storybook tears
      // the story down on navigation, so nothing is left pending afterwards.
      "GET /leads": () => new Promise<Response>(() => undefined),
      "GET /users": () => jsonResponse(ROSTER),
    });
    return (
      <StoryProviders>
        <LeadsScreen />
      </StoryProviders>
    );
  },
};

/** The read refused. The surface says so and offers the retry — an empty
 *  table here would be a claim about the data instead of about the request. */
export const Failed: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }, { roles: ["manager"] }),
      "GET /leads": () =>
        jsonResponse(
          {
            type: "about:blank",
            title: "Internal Server Error",
            status: 500,
            detail: "The lead index is rebuilding.",
          },
          500,
        ),
      "GET /users": () => jsonResponse(ROSTER),
    });
    return (
      <StoryProviders>
        <LeadsScreen />
      </StoryProviders>
    );
  },
};

/** More than one page: the count line says what is loaded rather than
 *  inventing a total the cursor cannot know, and the pager offers the next. */
export const MorePages: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }, { roles: ["manager"] }),
      "GET /leads": () =>
        jsonResponse({
          data: [
            lead(),
            lead({ id: "l-2", full_name: "Marta Alvarez", score: 58 }),
            lead({ id: "l-3", full_name: "Tobias Krause", score: 91 }),
          ],
          page: { next_cursor: "c-2", has_more: true },
        }),
      "GET /leads/settings": () =>
        jsonResponse({ first_response_enabled: true }),
      "GET /users": () => jsonResponse(ROSTER),
    });
    return (
      <StoryProviders>
        <LeadsScreen />
      </StoryProviders>
    );
  },
};

// Table or Board stands at the top of View, above the list's dials.
async function layoutInView({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>) {
  // state: the View panel opens on a press once the list has loaded
  const panel = within(await playOpenView(canvasElement));
  await panel.findByRole("button", { name: /^Filters,/ });
}

export const ViewPanel: Story = {
  render: leads([lead(), lead({ id: "l-2", status: "contacted" })]),
  play: layoutInView,
};

export const ViewPanelPhone: Story = {
  tags: ["uat-phone"],
  render: leads([lead(), lead({ id: "l-2", status: "contacted" })]),
  play: layoutInView,
};

export const Assessments: Story = {
  render: leads([
    lead({
      assessment_status: "waiting",
      assessment_reason: "You sent the updated order yesterday.",
    }),
    lead({
      id: "l-2",
      full_name: "Lea Meyer",
      assessment_status: "dormant",
      created_at: "2025-12-03T08:00:00Z",
      updated_at: "2025-12-03T08:00:00Z",
      score: 0,
      score_reason: null,
      source: "import",
    }),
    lead({
      id: "l-3",
      full_name: "Ben Hahn",
      assessment_status: "automatic_reply",
    }),
  ]),
};
export const AssessmentsDark: Story = {
  ...Assessments,
  globals: { theme: "dark" },
};
