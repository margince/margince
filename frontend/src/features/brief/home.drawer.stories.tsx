// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type ReactNode, useState } from "react";
import { browserZone } from "../../format/timezone";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
} from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyRoundHead } from "./daily.drawer";
import { HomeDial } from "./home.dial";
import type { ListView } from "./home.drawerread";
import { HomeFocus } from "./home.focus";
import { HomeNothingDue } from "./home.nothingdue";
import { pinnedAt } from "./home.pinned";
import { HomePinnedFocus } from "./home.pinnedfocus";
import { buildQueue, type QueueEntry } from "./home.queue";
import { queueGroups } from "./home.queuegroups";
import { HomeQueueList } from "./home.queuelist";
import "./home.css";
import "./home.drawer.css";

// The queue drawer's two halves: the queue on the left and the focus panel on
// the right, and the empty states. The drawer reads nothing of its own.
const meta: Meta = {
  title: "Shell/Home/Drawer",
  parameters: { layout: "fullscreen" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const NOW = Date.parse("2026-12-11T09:12:00Z");
const day = homeDeals(
  [
    dealRow("a", "act_now", { name: "Pilot rollout" }),
    dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
    dealRow("c", "suggested", { name: "Framework agreement", rank: 3 }),
  ],
  [taskRow("t1", "Send the signed order form")],
);

function Drawer() {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
  });
  const entries = buildQueue(day, NOW, "en", browserZone());
  const [key, setKey] = useState(entries[0]?.key);
  const entry = entries.find((e) => e.key === key);
  return (
    <div className="home-drawer">
      <HomeQueueList
        groups={queueGroups("today", entries)}
        selectedKey={key}
        onPick={(e) => setKey(e.key)}
        lane="story:home-drawer"
      />
      <section className="home-focus">
        {entry && (
          <HomeFocus
            entry={entry}
            answered={false}
            onDial={() => {}}
            onDone={() => {}}
            onSent={() => {}}
            onBack={() => {}}
            onOpenTask={() => {}}
          />
        )}
      </section>
    </div>
  );
}

export const QueueAndFocus: Story = { render: () => <Drawer /> };

const waiting = dealRow("w", "waiting", {
  name: "Studio retainer",
  company: { id: "co-w", name: "Pinecrest Media" },
  counts_for_today: false,
});

function List({
  view,
  entries,
  startKey,
  head,
}: Readonly<{
  view: ListView;
  entries: readonly QueueEntry[];
  startKey?: string;
  head?: ReactNode;
}>) {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
  });
  const [key, setKey] = useState(startKey ?? entries[0]?.key);
  return (
    <div className="home-drawer">
      <HomeQueueList
        groups={queueGroups(view, entries, startKey)}
        selectedKey={key}
        onPick={(entry) => setKey(entry.key)}
        lane={`story:home-drawer-${view}`}
        head={head}
      />
    </div>
  );
}

const asDeal = (deal: HomeDealRow): QueueEntry => ({
  key: `deal:${deal.id}`,
  kind: "deal",
  deal,
});

const NAMES = [
  "Ruth Calloway",
  "Kenji Arata",
  "Ines Ferreira",
  "Jonas Weber",
  "Mai Tran",
  "Oskar Lind",
  "Priya Nair",
  "Tomas Brandt",
  "Lena Vogt",
  "Casey Lane",
];

const inquiries: QueueEntry[] = NAMES.map((name, at) => ({
  key: `lead:${name}`,
  kind: "lead",
  lead: leadRow(name, {
    name,
    rank: at,
    ...(at > 1 && { state: "attempt_due", reply: undefined }),
  }),
}));

const work = buildQueue(day, NOW, "en", browserZone());

/** Today by kind of work: the review's first pick alone, and a long group folded. */
export const TodayByKind: Story = {
  render: () => (
    <List view="today" entries={[...work, ...inquiries]} startKey="deal:b" />
  ),
};

/** Deals by state: a send that failed and a check with a colleague say so. */
export const DealsByState: Story = {
  render: () => (
    <List
      view="deals"
      entries={[
        asDeal(dealRow("a", "act_now", { name: "Pilot rollout" })),
        asDeal(
          dealRow("m", "review", {
            name: "Quarterly audit",
            source: { kind: "review", activity_kind: "email" },
          }),
        ),
        asDeal(
          dealRow("f", "review", {
            name: "Framework agreement",
            source: { kind: "follow_up", delivery_issue: "bounced" },
          }),
        ),
        {
          key: "deal:c",
          kind: "deal",
          reviewAction: "check",
          deal: dealRow("c", "review", {
            name: "Support renewal",
            source: {
              kind: "task",
              task_title: "Confirm the scope",
              task_assignee_id: "u1",
              task_assignee: "Pat Reed",
            },
          }),
        },
        asDeal(dealRow("s", "suggested", { name: "Warehouse rollout" })),
        asDeal(waiting),
      ]}
    />
  ),
};

/** Waiting: a mail nobody answered, a paused deal, and one with no deadline. */
export const WaitingRows: Story = {
  render: () => (
    <List
      view="waiting"
      entries={[
        {
          key: "other:sent",
          kind: "other",
          item: {
            ...taskRow("sent", "The revised quote"),
            source: "awaiting_reply",
            occurred_at: "2026-12-04T09:00:00Z",
          },
        },
        asDeal({
          ...waiting,
          id: "p",
          name: "Team enablement",
          pause_ends_at: "2027-01-11T08:00:00Z",
        }),
        asDeal(waiting),
      ]}
    />
  ),
};

/** Focus keeps its round as one plain list under the round's head. */
export const FocusRound: Story = {
  render: () => (
    <List
      view="focus"
      entries={work}
      head={
        <DailyRoundHead
          round={{
            rows: work,
            total: work.length + 1,
            cleared: 1,
            begun: true,
          }}
        />
      }
    />
  ),
};

const pilot = dealRow("a", "act_now", {
  name: "Pilot rollout",
  contact: {
    id: "c1",
    name: "Mira Vogel",
    phone: "+49 151 5550 0198",
  } as NonNullable<HomeDealRow["contact"]>,
});
const pilotCall = pinnedAt(
  { key: "deal:a", kind: "deal", deal: pilot },
  "Mira Vogel asked for a call before 11:00.",
);

/** The row of a call in progress was settled by a colleague. */
export const CallSettledElsewhere: Story = {
  render: () => (
    <HomePinnedFocus
      pinned={pilotCall}
      live={{
        key: "deal:a",
        kind: "deal",
        deal: {
          ...pilot,
          state: "waiting",
          sentence: { ...pilot.sentence, text: "Jonas booked a meeting." },
        },
      }}
    />
  ),
};

/** The row of a call in progress is no longer in the seller's day. */
export const CallGoneFromTheList: Story = {
  render: () => <HomePinnedFocus pinned={pilotCall} live={undefined} />,
};

export const Dial: Story = {
  render: () => (
    <div className="home-focus-call">
      <HomeDial
        phone="+49 151 5550 0198"
        label="Call Mira"
        record={{ entityType: "contact", entityId: "c1" }}
        onDial={() => {}}
        otherwise={null}
      />
    </div>
  ),
};

export const AllClear: Story = {
  render: () => <HomeNothingDue next={undefined} answered />,
};

export const NothingDueNow: Story = {
  render: () => (
    <HomeNothingDue
      next={{
        at: "2026-12-12T09:00:00Z",
        deal: dealRow("c", "scheduled", { name: "Quarterly audit" }),
      }}
      answered
    />
  ),
};
