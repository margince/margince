// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import { waitingEmailRow } from "../../testing/brief.fixtures";
import { emptyListAnswer, StoryProviders } from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";
import "./worklist.css";

// The row at LIST DENSITY — one line per piece of work.
//
// Every frame goes through `WorklistRow density="compact"` rather than through
// the line component underneath it, because what is worth looking at is the
// row a surface actually mounts: the kind column, the verbs and the thumb
// surface are the row's at both densities, and a frame that drew the line on
// its own would be a picture of a part nobody ships.
//
// What to check in each frame:
//   · the row is ONE line, and the verbs are on it rather than under it;
//   · the name is the only control reaching the record — no second "Open";
//   · the fragments beside the name clip with an ellipsis and carry the whole
//     string on hover AND on focus;
//   · the count at the end is as quiet as the fragments and louder than
//     nothing, and it opens beside the line rather than pushing it down.
//
// Both themes. The fragments are `--textMeta` over the panel's ground, and the
// count is a ghost control on it. Both are `color-mix()` over canonical tokens
// and re-resolve on the flip.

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
  title: "Records/Worklist/Row at list density",
  component: WorklistRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Panel title="Today">
          <ol className="worklist-list">
            <li>
              <Story />
            </li>
          </ol>
        </Panel>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof WorklistRow>;

const COMPACT = { density: "compact", owner: "" } as const;

// The shape itself: name, then when/worth/why/cost as one dot-separated
// fragment, then the verbs. No rank column — the ordered list is what carries
// the order, and a digit per row spends a column saying it again.
export const OneLine: Story = {
  args: { ...COMPACT, item: dealRow() },
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
};

// A task's step in the voice. The bubble holds its words to the row's one line, and
// the record's name follows it as a plain name.
export const NamedByMargince: Story = {
  args: {
    ...COMPACT,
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
    // browser: layout, the bubble keeps one line, inside the row
    const title = canvasElement.querySelector(".worklist-row-title");
    const bubble = title?.querySelector("[data-voice]");
    if (!title || !bubble) throw new Error("no named row drawn");
    const box = bubble.getBoundingClientRect();
    await expect(box.height).toBeCloseTo(29, 1);
    await expect(box.right).toBeLessThanOrEqual(
      title.getBoundingClientRect().right + 0.5,
    );
  },
};

export const NamedByMargincePhone: Story = {
  ...NamedByMargince,
  globals: { viewport: { value: "phone" } },
};

// PINNED. The reader's own override arrives as a reason like any other, so the
// line says it among the rest and the pin glyph at the end offers to lift it.
export const Pinned: Story = {
  args: {
    ...COMPACT,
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

// More than the line holds: six reasons and a supporting sentence. The row says
// the first reason; the rest are in its Details.
export const WithMoreBehindIt: Story = {
  args: {
    ...COMPACT,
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

// The same row with the count pressed. The panel is portalled beside the line,
// so the rows under it have not moved — which is the whole reason this is a
// popover and not the fold the default density draws.
export const MoreOpen: Story = {
  args: WithMoreBehindIt.args,
  render: (args) => {
    stubRow();
    return <WorklistRow {...args} />;
  },
  play: async ({ canvasElement }) => {
    // state: the panel opens only from the count that triggers it.
    const canvas = within(canvasElement);
    const details = await canvas.findByRole("button", { name: "Details" });
    await userEvent.click(details);
    await waitFor(() =>
      expect(details).toHaveAttribute("aria-expanded", "true"),
    );
  },
};

// A row with nothing beside its name: no clock, no figures, no reasons. The
// fragment and the count are both absent rather than drawn empty — a line of
// furniture on every quiet row is what a reader learns to look past.
export const NothingBesideTheName: Story = {
  args: {
    ...COMPACT,
    item: dealRow({
      because: [],
      // `none` is the wire's own "nothing happens if you leave it", not an
      // omission: the field is required, and a story that dropped it would
      // draw a payload the server cannot send.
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

export const VisibleStandingAndReason: Story = {
  args: {
    ...COMPACT,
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
};

// An update about a MAIL. An activity has no page, so the name is a press that
// opens the message in its drawer. It reads as the other names do.
export const UpdateAboutAMail: Story = {
  args: {
    ...COMPACT,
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
    ...COMPACT,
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
    ...COMPACT,
    item: {
      ...waitingEmailRow(),
      owner: {
        kind: "shared",
        users: [{ id: "alice", label: "Alice Nguyen" }, { id: "bob" }],
      },
    },
  },
};
