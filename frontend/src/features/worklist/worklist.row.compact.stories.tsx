// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { WorkGroup } from "../../design-system/workrow";
import { en } from "../../i18n/en";
import { waitingEmailRow } from "../../testing/brief.fixtures";
import { emptyListAnswer, StoryProviders } from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";
import "./worklist.css";

// One row of the full Worklist: who, what to do, when, and the one verb that
// moves it, with every other verb in its menu.

type WorklistItem = components["schemas"]["WorklistItem"];

const DEAL = "01a05500-0000-7000-8000-0000000000da";

/** A deal the night picked out, with more to say than one line can hold. */
function dealRow(over: Partial<WorklistItem> = {}): WorklistItem {
  return {
    occurred_precision: "instant",
    id: "row-1",
    source: "brief_item",
    category: "deals_at_risk",
    level: 2,
    consequence: "revenue_slips",
    title: "Turbinenbau retrofit",
    because: [
      { kind: "quiet_days", value: { kind: "days", days: 21 } },
      { kind: "closing_soon" },
      {
        kind: "expected_revenue",
        value: { kind: "money", minor: 16_010_000, currency: "EUR" },
      },
    ],
    actions: ["open"],
    dispositions: ["snooze"],
    deal: {
      amount_minor: 16_010_000,
      currency: "EUR",
      expected_close_date: "2026-09-30",
      quiet_days: 21,
    },
    subject: { type: "deal", id: DEAL, label: "Turbinenbau retrofit" },
    ...over,
  } as WorklistItem;
}

/** Nothing this row's frames press reaches a real API. */
function stubRow() {
  globalThis.fetch = (async (input: RequestInfo | URL): Promise<Response> =>
    emptyListAnswer(input)) as typeof fetch;
}

const meta: Meta<typeof WorklistRow> = {
  title: "Records/Worklist/Row in a group",
  component: WorklistRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="worklist">
          <WorkGroup heading="Now">
            <Story />
          </WorkGroup>
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof WorklistRow>;

const MINE = { owner: "" } as const;

export const OneLine: Story = {
  args: { ...MINE, item: dealRow() },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// A long task title, cut at the end of its line.
export const LongTask: Story = {
  args: {
    ...MINE,
    item: dealRow({
      id: "task-1",
      source: "task",
      category: "tasks",
      consequence: "task_slips",
      title:
        "Ask Tomas whether Ines replied to the revised retrofit offer and its delivery plan",
      system_display: {
        locale: "en",
        source_version: 1,
        generated_parts: ["subject"],
        subject_by_system: true,
      },
    }),
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the line is cut inside the row and stands clear of the verb
    const detail = canvasElement.querySelector(".work-row-detail");
    const actions = canvasElement.querySelector(".work-row-actions");
    if (!detail || !actions) throw new Error("no row drawn");
    await expect(detail.getBoundingClientRect().height).toBeCloseTo(16, 0);
    await expect(detail.getBoundingClientRect().right).toBeLessThanOrEqual(
      actions.getBoundingClientRect().left,
    );
  },
};

export const LongTaskPhone: Story = {
  args: LongTask.args,
  render: LongTask.render,
  globals: { viewport: { value: "phone" } },
};

// The reader keeps this row on top; its second line says so.
export const Pinned: Story = {
  args: {
    ...MINE,
    item: dealRow({
      because: [
        { kind: "pinned" },
        { kind: "quiet_days", value: { kind: "days", days: 21 } },
      ],
    }),
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// Six reasons and a supporting sentence: the row says the first that tells more
// than its time and title; the details hold the rest.
export const WithMoreBehindIt: Story = {
  args: {
    ...MINE,
    item: dealRow({
      detail: "The last four messages were all outbound.",
      because: [
        { kind: "quiet_days", value: { kind: "days", days: 21 } },
        { kind: "closing_soon" },
        {
          kind: "expected_revenue",
          value: { kind: "money", minor: 16_010_000, currency: "EUR" },
        },
        { kind: "no_champion" },
        { kind: "pinned" },
      ],
      above_next: {
        comparator: "deadline",
        mine: { kind: "date", date: "2026-09-30T09:00:00Z" },
        theirs: { kind: "date", date: "2026-11-15T09:00:00Z" },
      },
    }),
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// Nothing to add to the name.
export const NothingBesideTheName: Story = {
  args: {
    ...MINE,
    item: dealRow({
      because: [],
      consequence: "none",
      deal: undefined,
      detail: undefined,
    }),
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// An earlier assessment opens under the row, from its menu.
export const EarlierAssessmentOpen: Story = {
  args: {
    ...MINE,
    item: dealRow({
      verdict: {
        source: "deal_status",
        standing: "drifting",
        line: "The buyer has not answered the proposal; agree a next step before the forecast date.",
        as_of: "2026-09-13T08:00:00Z",
      },
    }),
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
  play: async ({ canvasElement }) => {
    // state: the assessment opens only from the row's menu
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: /^More actions for/ }),
    );
    await userEvent.click(
      await within(canvasElement.ownerDocument.body).findByRole("button", {
        name: new RegExp(en["worklist.verdict.believes"]),
      }),
    );
  },
};

// An update about a MAIL. An activity has no page, so the name is a press that
// opens the message in its drawer. It reads as the other names do.
export const UpdateAboutAMail: Story = {
  args: {
    ...MINE,
    item: {
      occurred_precision: "instant",
      id: "row-notice",
      source: "notice",
      category: "tasks",
      level: 3,
      consequence: "none",
      title: "Summary updated",
      detail: "The buyer asked to hold the Q4 price until Friday.",
      because: [],
      actions: ["acknowledge"],
      subject: {
        type: "activity",
        id: "01a05500-0000-7000-8000-0000000000f1",
        label: "Pricing for Q4",
      },
    },
  },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

export const SharedReply: Story = {
  ...OneLine,
  args: {
    ...MINE,
    item: {
      ...waitingEmailRow(),
      owner: {
        kind: "shared",
        users: [
          { id: "alice", label: "Alice Nguyen" },
          { id: "bob", label: "Bob Fischer" },
        ],
      },
    },
  },
};

export const SharedReplyWithheldName: Story = {
  ...OneLine,
  args: {
    ...MINE,
    item: {
      ...waitingEmailRow(),
      owner: {
        kind: "shared",
        users: [{ id: "alice", label: "Alice Nguyen" }, { id: "bob" }],
      },
    },
  },
};
