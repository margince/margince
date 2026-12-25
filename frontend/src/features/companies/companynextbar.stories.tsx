// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import { expectFocusStepHoldsItsText } from "../../testing/focusstepchecks";
import { recordNamesRoutes } from "../../testing/recordnames.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { expectTextFits, UNBROKEN_SUBJECT } from "../../testing/unbrokentext";
import { CompanyFocusCard } from "./companyfocus";

// The step slot of the account's Focus card when its moment is a promise we
// made. A later mail of ours to the same contact on the same thread turns the
// verb into the "Done?" question; without that mail the step keeps the
// moment's own verb.

type Company360 = components["schemas"]["Company360"];
type Moment = NonNullable<Company360["moment"]>;

const company: components["schemas"]["Company"] = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const page = { has_more: false, next_cursor: null };

const promise: Moment = {
  claim_key: "moment:may_be_done:c-3",
  evidence_fingerprint: "fp-1",
  rule: "open_promise",
  headline: "This may be done: an email went to them on 2026-09-13",
  why_now:
    "You owe Greta Schilling: Send the listing details. Promised with no due date.",
  confidence: "medium",
  evidence: [
    { type: "activity", id: "e-0", label: "Send the listing details" },
    { type: "activity", id: "e-1", label: "Re: Listing details" },
  ],
  recommended_action: {
    kind: "complete_task",
    label: "Done",
    state: "available",
  },
  may_be_done: {
    promise_type: "claim",
    promise_id: "c-3",
    email_activity_id: "e-1",
    wrote_at: "2026-09-13T09:00:00Z",
  },
};

function view(moment: Moment): Company360 {
  return {
    as_of: "2026-09-15T09:00:00Z",
    company,
    sections_omitted: [],
    contacts: { data: [], page },
    next_steps: { data: [], page },
    moment,
  };
}

function Bar({
  data,
  locale,
}: Readonly<{ data: Company360; locale?: "en" | "de" }>) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read"], contact: ["read", "update"] }),
    [`GET /companies/${company.id}/finance-summary`]: () =>
      jsonResponse({ company_id: company.id, state: "no_connection" }),
    ...recordNamesRoutes({ contact: { "p-1": "Greta Schilling" } }),
  });
  return (
    <StoryProviders locale={locale}>
      <CompanyFocusCard
        view={data}
        onOpenTab={() => {}}
        onOpenTasks={() => {}}
        onOpenRecord={() => {}}
      />
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Records/Company 360/Focus step",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

// We wrote to them on the promise's thread after it was made: the step asks
// whether that kept it, with Done and Not yet.
export const AsksWhetherAPromiseWasKept: Story = {
  render: () => <Bar data={view(promise)} />,
};

// The same promise with no later mail of ours: the step offers the moment's
// own verb and asks nothing.
export const APromiseWithNoLaterMail: Story = {
  render: () => (
    <Bar
      data={view({
        ...promise,
        headline: "You promised Greta Schilling the listing details",
        may_be_done: undefined,
      })}
    />
  ),
};

// A promise named by a subject with no space in it wraps inside the step,
// clear of its verbs.
const unbroken: Story = {
  render: () => (
    <Bar
      data={view({
        ...promise,
        headline: `You promised Greta Schilling ${UNBROKEN_SUBJECT}`,
        may_be_done: undefined,
      })}
    />
  ),
  play: ({ canvasElement }) => {
    // browser: layout, a subject with no space wraps inside the step and clear of its verbs
    return expectFocusStepHoldsItsText(canvasElement, UNBROKEN_SUBJECT);
  },
};
export const UnbrokenSubjectPhone: Story = {
  ...unbroken,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const UnbrokenSubjectWide: Story = { ...unbroken, tags: ["uat-wide"] };

// The server names the verb, and a label with no space in it wraps inside the
// button and the step.
export const UnbrokenVerbLabelPhone: Story = {
  render: () => (
    <Bar
      data={view({
        ...promise,
        may_be_done: undefined,
        recommended_action: {
          kind: "open_record",
          label: UNBROKEN_SUBJECT,
          state: "available",
          destination: {
            surface: "record",
            entity_type: "contact",
            entity_id: "p-1",
          },
        },
      })}
    />
  ),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, a verb label with no space wraps inside the button and the step
    const verb = await within(canvasElement).findByRole("button", {
      name: UNBROKEN_SUBJECT,
    });
    const bar = verb.closest(".focus-card-move-body");
    await expect(bar).not.toBeNull();
    if (bar) await expectTextFits(verb, bar.getBoundingClientRect());
  },
};

const companyTasks: Moment["recommended_action"]["destination"] = {
  surface: "task_list",
  entity_type: "company",
  entity_id: company.id,
};

// The reader owes nothing on the account and a colleague does. The step names
// the colleague and the count in the server's line, and opens where the
// server's action leads. The colleague's late task is no headline.
// The server writes the line in the reader's language, so each language has its own story.
function colleagueWork(
  headline: string,
  whyNow: string,
  label: string,
  destination: Moment["recommended_action"]["destination"] = companyTasks,
) {
  return {
    ...view({
      claim_key: "moment:nothing_needed",
      evidence_fingerprint: "quiet",
      rule: "nothing_needed",
      headline,
      why_now: whyNow,
      confidence: "observed_fact",
      evidence: [],
      recommended_action: {
        kind: "open_record",
        label,
        state: "available",
        destination,
      },
    }),
    next_steps: {
      data: [
        {
          activity_id: "t-1",
          subject: "Send the revised quote",
          due_at: "2026-09-14T17:00:00Z",
          overdue: true,
          assignee_id: "u-priya",
          assignee_name: "Priya Raman",
        },
      ],
      page,
    },
  };
}

export const ColleaguesOpenWork: Story = {
  render: () => (
    <Bar
      data={colleagueWork(
        "Priya Raman has 1 open task here",
        "Colleagues hold this open work.",
        "Open the tasks",
      )}
    />
  ),
};

// The colleague's open work is one commitment and no task. The Tasks tab
// would not list it, so the button opens the contact it came from.
export const ColleaguesOpenCommitment: Story = {
  render: () => (
    <Bar
      data={{
        ...colleagueWork(
          "Priya Raman has 1 open task here",
          "Colleagues hold this open work.",
          "Open the contact",
          { surface: "record", entity_type: "contact", entity_id: "c-greta" },
        ),
        next_steps: { data: [], page },
      }}
    />
  ),
};

export const ColleaguesOpenWorkGerman: Story = {
  render: () => (
    <Bar
      locale="de"
      data={colleagueWork(
        "Priya Raman hat hier 1 offene Aufgabe",
        "Diese offene Arbeit liegt bei Teammitgliedern.",
        "Aufgaben öffnen",
      )}
    />
  ),
};
