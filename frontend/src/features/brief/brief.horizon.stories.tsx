// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Heading } from "../../design-system/heading";
import { useMe } from "../../lib/session";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import {
  deal,
  meetingRow,
  readingsDay,
  wholeMeetings,
} from "../../testing/brief.fixtures";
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

// An urgent Focus card, with the facts the server sorts it by.
const urgentCard = (id: string): WorklistItem => ({
  ...meetingRow(id, true),
  destination: "today",
  urgent: true,
});

// The Today view's counts agree with its kinds, as the server sends them.
const day: Worklist = {
  ...readingsDay({}, meetings, [
    { category: "tasks", considered: 8, shown: 0, more_available: false },
    wholeMeetings(meetings.length),
    { category: "system", considered: 1, shown: 0, more_available: false },
  ]),
  focus: {
    items: [urgentCard("f-1"), urgentCard("f-2")],
    total: 2,
    urgent_remaining: 1,
  },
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

// Four meetings at noon: two past, each a hollow dot and quieter ink. The 10:00
// one takes the second row, as the 9:00 one crowds it; the 16:00 one opens leftward.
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

const door = { open: false, onToggle: () => undefined };

// The card with its rail. The ring splits the day's kinds of work with the
// second item lit, and a link counts what moved since the brief.
export const Card: Story = {
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={day}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>The lead task stands here.</p>}
        lead={day.focus?.items[1]}
        changed={{ count: 4, href: "#/worklist?filter=changed_since_brief" }}
        door={door}
        foot={<DayLine day={day} now={at(12)} />}
      />
    </StoryProviders>
  ),
};

// A phone-wide card: the rail closes the card as a band, the dial beside the
// count, the kinds and the door.
export const CardPhone: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ inlineSize: "22rem" }}>
        <HorizonCard
          day={day}
          head={<Heading size="xlarge">Good morning, Mira</Heading>}
          focus={<p>The lead task stands here.</p>}
          lead={day.focus?.items[0]}
          door={door}
          foot={<DayLine day={day} now={at(12)} />}
        />
      </div>
    </StoryProviders>
  ),
};

// A day whose read failed: the card says so once, so the rail stays quiet
// and keeps its door.
export const CardUnread: Story = {
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={undefined}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>The day did not load.</p>}
        unread
        door={door}
      />
    </StoryProviders>
  ),
};

// A day whose buckets are all empty says nothing is open, on a smaller dial.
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

// Two planned tasks were sorted out of five the drawer counts, so the rest
// stand in grey under Other and no stroke is lit.
export const CardRestUnsorted: Story = {
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={{
          ...readingsDay(
            {},
            [],
            [
              {
                category: "tasks",
                considered: 2,
                total: 5,
                shown: 0,
                more_available: true,
              },
            ],
          ),
          summary: {
            urgent: 0,
            due: 0,
            lower_priority: 2,
            total: 2,
            buckets: { urgent: 0, due_today: 0, planned: 2, review: 0 },
          },
        }}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>The lead task stands here.</p>}
        door={door}
      />
    </StoryProviders>
  ),
};

// A source of Today's work did not answer: the rail states no count, as the
// drawer's tab does, and never says nothing is open.
export const CardCountUnknown: Story = {
  render: () => (
    <StoryProviders>
      <HorizonCard
        day={{
          ...readingsDay(
            {},
            [],
            [
              {
                category: "tasks",
                considered: 0,
                shown: 0,
                more_available: false,
              },
            ],
          ),
          sources_unavailable: [
            { source: "task", category: "tasks", reason: "failed" },
          ],
        }}
        head={<Heading size="xlarge">Good morning, Mira</Heading>}
        focus={<p>Some work could not be checked.</p>}
        door={door}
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
