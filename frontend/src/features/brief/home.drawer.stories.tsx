// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { browserZone } from "../../format/timezone";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  DEAL_ID,
  dealFocusRoutes,
  RecordFocusCardHost,
} from "../../testing/recordfocuscard";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeDial } from "./home.dial";
import { HomeFocus } from "./home.focus";
import { HomeNothingDue } from "./home.nothingdue";
import { pinnedAt } from "./home.pinned";
import { HomePinnedFocus } from "./home.pinnedfocus";
import { buildQueue } from "./home.queue";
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
  const entries = buildQueue(day, NOW, "en", browserZone());
  const [key, setKey] = useState(entries[0]?.key);
  const entry = entries.find((e) => e.key === key);
  return (
    <div className="home-drawer">
      <HomeQueueList
        entries={entries}
        selectedKey={key}
        onPick={(e) => setKey(e.key)}
        now={NOW}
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
            onOpenItem={() => {}}
          />
        )}
      </section>
    </div>
  );
}

export const QueueAndFocus: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      ...dealFocusRoutes(),
    });
    return (
      <RecordFocusCardHost>
        <Drawer />
      </RecordFocusCardHost>
    );
  },
};

const dealOnHome = dealRow(DEAL_ID, "act_now", { name: "Fleet retrofit" });

/** The deal's own Focus card under the pane's head, with no verb of its own. */
export const WithRecordFocusCard: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      ...dealFocusRoutes(),
    });
    return (
      <RecordFocusCardHost>
        <section className="home-focus">
          <HomeFocus
            entry={{ key: `deal:${DEAL_ID}`, kind: "deal", deal: dealOnHome }}
            answered={false}
            onDial={() => {}}
            onDone={() => {}}
            onSent={() => {}}
            onBack={() => {}}
            onOpenTask={() => {}}
            onOpenItem={() => {}}
          />
        </section>
      </RecordFocusCardHost>
    );
  },
};

export const WithRecordFocusCardPhone: Story = {
  ...WithRecordFocusCard,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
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
    <div className="home-focus-go">
      <div className="home-focus-call">
        <HomeDial
          phone="+49 151 5550 0198"
          label="Call Mira"
          record={{ entityType: "contact", entityId: "c1" }}
          onDial={() => {}}
          otherwise={null}
        />
      </div>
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
