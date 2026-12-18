// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen } from "storybook/test";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import {
  ChannelReplyHost,
  PANE_CONTACT,
  PANE_DEAL,
  PANE_DRAFT,
  PANE_MESSAGE,
  stubPaneComposer,
} from "../../testing/composepane-story";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  callMessengersRoute,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { usePinnedPanel } from "./home.pinnedpanel";
import { buildQueue } from "./home.queue";
import { FocusPane } from "./home.workpane";
import "./home.css";
import "./home.drawer.css";

// The Worklist drawer's focus side. It shows the row to work on, a task or deal
// opened from elsewhere, or what comes next when nothing is due. The
// frame wires the panel to the queue the way the drawer does.

const NOW = Date.now();
const TASK = "018f3a1b-0000-7000-8000-0000000077a1";

const COMPANY = {
  id: "018f3a1b-0000-7000-8000-00000000c0b1",
  name: "Kessler Maschinenbau",
};

const CONTACT = {
  id: PANE_CONTACT,
  name: "Ana Kessler",
  phone: "+49 151 5550 0198",
  has_phone: true,
  has_email: true,
  call: { permitted: true, verdict: "allowed", consent_recorded: true },
  email: { permitted: true, verdict: "allowed", consent_recorded: true },
  missing: [],
} as NonNullable<HomeDealRow["contact"]>;

const callRow = dealRow(PANE_DEAL, "act_now", {
  name: "Pilot rollout",
  company: COMPANY,
  action: { kind: "call", label: { verb: "Call", object: "Ana" } },
  sentence: {
    text: "Ana Kessler asked for a call before 11:00.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  },
  contact: CONTACT,
} as Partial<HomeDealRow>);

const mailRow = dealRow(PANE_DEAL, "act_now", {
  name: "Pilot rollout",
  company: COMPANY,
  action: { kind: "email", label: { verb: "Write", object: "Ana" } },
  source: { kind: "request", ref: { type: "activity", id: PANE_MESSAGE } },
  sentence: {
    text: "Ana Kessler asked for the Q3 comparison.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  },
  contact: CONTACT,
} as Partial<HomeDealRow>);

const laterRow = dealRow("018f3a1b-0000-7000-8000-00000000d0a2", "waiting", {
  name: "Quarterly audit",
  company: COMPANY,
  due: {
    at: new Date(NOW + 26 * 3_600_000).toISOString(),
    has_time: true,
    owner: "buyer",
  },
});

const task: components["schemas"]["Activity"] = {
  id: TASK,
  kind: "task",
  is_done: false,
  writable: true,
  subject: "Send the signed order form",
  occurred_at: "2026-08-31T07:00:00Z",
  occurred_precision: "instant",
  source: "manual",
  captured_by: "human:018f3a1b-0000-7000-8000-000000000001",
  created_at: "2026-08-31T07:00:00Z",
  updated_at: "2026-08-31T07:00:00Z",
  offers_email: false,
  version: 1,
};

function Pane({
  day,
  viewedTask,
  staleSince,
}: Readonly<{ day: HomeDeals; viewedTask?: string; staleSince?: number }>) {
  const panel = usePinnedPanel(null, "today");
  const queue = buildQueue(day, NOW, "en", browserZone());
  const selected = queue[0];
  const held = viewedTask ? null : panel.pinned;
  if (!held && !viewedTask && selected) panel.startDraft(selected);
  return (
    <div className="home-focus">
      <FocusPane
        viewed={undefined}
        viewedTask={viewedTask}
        selected={selected}
        panel={panel}
        held={held}
        onSent={panel.sent}
        data={day}
        queue={queue}
        now={NOW}
        onBack={() => {}}
        onOpenTask={() => {}}
        staleSince={staleSince}
      />
    </div>
  );
}

function Frame(
  props: Readonly<{ day: HomeDeals; viewedTask?: string; staleSince?: number }>,
) {
  stubPaneComposer({
    "GET /installation/settings": callMessengersRoute(),
    "GET /home/deals": () => jsonResponse(props.day),
    [`GET /activities/${TASK}`]: () => jsonResponse(task),
  });
  return (
    <StoryProviders>
      <ChannelReplyHost>
        <Pane {...props} />
      </ChannelReplyHost>
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Shell/Home/Work pane",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** The first row is a call: the panel dials it, and logs nothing until asked. */
export const ACallToMake: Story = {
  render: () => <Frame day={homeDeals([callRow, laterRow])} />,
  play: async () => {
    // state: the row's call is the main action
    await expect(
      await screen.findByRole("link", { name: /Call Ana/ }),
    ).toBeVisible();
  },
};

/** The first row is a mail: once the reader rests on it, the draft is written. */
export const AMailToWrite: Story = {
  render: () => <Frame day={homeDeals([mailRow, laterRow])} />,
  play: async () => {
    // state: the composer is drawn in the panel with the model's words
    await screen.findByRole("region", { name: en["home.draft.title"] });
    await screen.findByText(PANE_DRAFT.body, { exact: false });
  },
};

export const AMailToWriteDark: Story = {
  ...AMailToWrite,
  globals: { theme: "dark" },
};

/** A task opened from elsewhere takes the panel over the queue's row. */
export const ATaskInView: Story = {
  render: () => (
    <Frame
      day={homeDeals([callRow], [taskRow(TASK, task.subject ?? "")])}
      viewedTask={TASK}
    />
  ),
  play: async () => {
    // state: the task's own view, read from the task, holds the panel
    await screen.findByText(task.subject ?? "");
  },
};

/** Nothing is due now: the panel names the next commitment instead. */
export const NothingDueNow: Story = {
  render: () => <Frame day={homeDeals([laterRow])} />,
};

const bouncedRow = dealRow("018f3a1b-0000-7000-8000-00000000b0b1", "waiting", {
  name: "Mail that bounced",
  company: COMPANY,
  source: {
    kind: "exchange",
    activity_kind: "email",
    delivery_issue: "bounced",
    at: "2026-08-30T10:00:00Z",
    party: { id: "sender", name: "Sam May" },
  },
});

/** A mail to a buyer did not arrive: the empty panel says so instead of all clear. */
export const DeliveryFailed: Story = {
  render: () => <Frame day={homeDeals([bouncedRow])} />,
  play: async () => {
    // state: the delivery warning stands where the all-clear would
    await expect(
      await screen.findByText(new RegExp(en["home.state.failedDelivery"])),
    ).toBeVisible();
  },
};

/** The last refresh failed: the same warning says how old the read behind it is. */
export const DeliveryFailedAfterAFailedRefresh: Story = {
  render: () => (
    <Frame
      day={homeDeals([bouncedRow])}
      staleSince={Date.parse("2026-08-31T06:42:00Z")}
    />
  ),
  play: async () => {
    // state: the warning carries the last-known-values stamp
    await expect(await screen.findByText(/Last known values/)).toBeVisible();
  },
};
