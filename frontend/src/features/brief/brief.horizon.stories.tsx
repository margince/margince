// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Heading } from "../../design-system/heading";
import { useMe } from "../../lib/session";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { deal, meetingRow, readingsDay } from "../../testing/brief.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { ActiveDeals } from "./brief.activedeals";
import { DayLine } from "./brief.dayline";
import { DaySchedule } from "./brief.dayschedule";
import { HorizonCard } from "./brief.horizon";
import { NewTask } from "./brief.newtask";

// A fixed local morning, so the line and its now pill draw the same every run.
const at = (hour: number, minute = 0) =>
  new Date(2026, 8, 13, hour, minute).getTime();
const meeting = (id: string, hour: number, title: string, prepared = true) => ({
  ...meetingRow(id, prepared, new Date(at(hour)).toISOString()),
  title,
});

const meetings: WorklistItem[] = [
  meeting("m-9", 9, "Nordwind onboarding"),
  meeting("m-10", 10, "Helio pricing call", false),
  meeting("m-14", 14, "Quarterly review"),
  meeting("m-16", 16, "Contract walk-through", false),
];

const day: Worklist = {
  ...readingsDay({}, meetings),
  summary: {
    urgent: 3,
    due: 4,
    lower_priority: 5,
    total: 13,
    buckets: { urgent: 3, due_today: 4, planned: 5, review: 1 },
  },
};

const meta: Meta = {
  title: "Shell/Home/Horizon",
  decorators: [
    (Story) => (
      <div style={{ padding: "var(--space-6)" }}>
        <Story />
      </div>
    ),
  ],
};
export default meta;
type Story = StoryObj;

// Four meetings at noon: two past and dimmed. The 10:00 one takes the second
// row, as the 9:00 one crowds it; the 16:00 one opens leftward.
export const DayLineMidday: Story = {
  render: () => (
    <StoryProviders>
      <DayLine day={day} now={at(12)} />
    </StoryProviders>
  ),
};

export const DayLineDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <StoryProviders>
      <DayLine day={day} now={at(12)} />
    </StoryProviders>
  ),
};

// The day's schedule: timed meetings lay on the line, a day without them
// keeps the schedule panel's own words.
export const ScheduleTimed: Story = {
  render: () => (
    <StoryProviders>
      <DaySchedule day={day} state="ready" now={at(12)} />
    </StoryProviders>
  ),
};

export const ScheduleClearDay: Story = {
  render: () => (
    <StoryProviders>
      <DaySchedule day={readingsDay({}, [])} state="empty" now={at(12)} />
    </StoryProviders>
  ),
};

// The card with its ring split by the day's urgent, due and planned work.
export const Card: Story = {
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={day}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>The lead task stands here.</p>}
        figure="13 items in the Worklist"
        foot={<DayLine day={day} now={at(12)} />}
      />
    </StoryProviders>
  ),
};

// A phone-wide card: the orb and its count sit in one row under the greeting.
export const CardPhone: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ inlineSize: "22rem" }}>
        <HorizonCard
          day={day}
          head={<Heading size="xlarge">Good morning, Mira</Heading>}
          focus={<p>The lead task stands here.</p>}
          figure="13 items in the Worklist"
          foot={<DayLine day={day} now={at(12)} />}
        />
      </div>
    </StoryProviders>
  ),
};

// A day whose buckets are all empty draws the ring's track alone.
export const CardQuietDay: Story = {
  globals: { theme: "dark" },
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={readingsDay({}, [])}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>Nothing needs you right now.</p>}
      />
    </StoryProviders>
  ),
};

function SignedInDeals() {
  useMe();
  return <ActiveDeals day={dayNamingDeal} enabled />;
}
const dayNamingDeal = readingsDay({}, [
  {
    ...meeting("m-9", 9, "Nordwind onboarding"),
    subject: { type: "deal", id: "d-2", label: "PIM rollout" },
  },
]);

// The deal the day's work names leads the row and says so.
export const OpenDeals: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /deals": () =>
          jsonResponse({
            data: [
              deal("d-1", "Fleet retrofit", { company_id: "company-nordwind" }),
              deal("d-2", "PIM rollout", {
                amount_minor: 2_650_000,
                company_id: "company-acme",
              }),
              deal("d-3", "Depot lighting", { amount_minor: 890_000 }),
            ],
            page: { next_cursor: null },
          }),
        "GET /pipelines": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-00000000p001",
                name: "Sales",
                is_default: true,
                stages: [
                  {
                    id: "018f3a1b-0000-7000-8000-000000000s02",
                    name: "Proposal",
                    semantic: "open",
                    position: 2,
                  },
                ],
              },
            ],
          }),
        "GET /records/references": () =>
          jsonResponse({
            data: [
              { id: "company-nordwind", name: "Nordwind Logistik" },
              { id: "company-acme", name: "Acme Fördertechnik" },
            ],
          }),
      },
      { deal: ["read"], company: ["read"] },
    );
    return (
      <StoryProviders>
        <SignedInDeals />
      </StoryProviders>
    );
  },
};

// Add task, for a reader who may create tasks.
export const AddTask: Story = {
  render: () => {
    stubWithSession({}, { activity: ["read", "create"] });
    return (
      <StoryProviders>
        <NewTask />
      </StoryProviders>
    );
  },
};
