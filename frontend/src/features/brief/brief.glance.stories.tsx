// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { WorklistItem } from "../../lib/worklisttypes";
import {
  firstWeek,
  readingsDay,
  taskRow,
  waitingEmailRow,
} from "../../testing/brief.fixtures";
import { expectDialPlacement } from "../../testing/briefheadchecks";
import { READS_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefDials } from "./brief.dials";
import { BriefGlance } from "./brief.glance";

const meta: Meta<typeof BriefGlance> = {
  title: "Shell/Home/Agenda summary",
  component: BriefGlance,
  decorators: [
    (Story) => {
      // The dials ask the session which views this reader may open.
      installFetchStub({ "GET /me": meRoute(READS_RECORDS) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof BriefGlance>;
const items = [waitingEmailRow(), taskRow("proposal", "Send revised pricing")];
const day = {
  ...readingsDay({}, items),
  focus: { items, total: items.length, urgent_remaining: 0 },
};
export const CompleteAgenda: Story = {
  args: {
    firstName: "Dana",
    now: new Date("2026-09-03T08:00:00Z"),
    day,
    week: undefined,
    view: "morning",
  },
};
export const CompleteAgendaDark: Story = {
  ...CompleteAgenda,
  globals: { theme: "dark" },
};
export const PartialAgenda: Story = {
  args: {
    ...CompleteAgenda.args,
    day: {
      ...day,
      sources_unavailable: [{ source: "task", reason: "failed" }],
    },
  },
};
// Nine eligible cards behind the six Home shows: the server's totals name all of them.
export const MoreThanTheVisibleCards: Story = {
  args: {
    ...CompleteAgenda.args,
    day: {
      ...day,
      focus: {
        ...day.focus,
        total: 9,
        by_category: [
          { category: "customer_waiting", total: 4 },
          { category: "tasks", total: 3 },
          { category: "decisions", total: 2 },
        ],
      },
    },
  },
};
export const MoreThanTheVisibleCardsUncounted: Story = {
  args: {
    ...CompleteAgenda.args,
    day: { ...day, focus: { ...day.focus, total: 9 } },
  },
};

const noop = () => undefined;

// The facts line as the page draws it: the date and when Margince prepared
// the brief, over the agenda. The view dial stands at its far end.
export const Briefed: Story = {
  args: {
    ...CompleteAgenda.args,
    briefedAt: "2026-09-03T05:30:00Z",
    controls: <BriefDials address={{ view: "morning" }} onChange={noop} />,
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the view dial ends the head's last line, or stands under it on a phone
    await expectDialPlacement(canvasElement);
  },
};
export const BriefedPhone: Story = { ...Briefed, tags: ["uat-phone"] };
export const BriefedDark: Story = {
  ...Briefed,
  globals: { theme: "dark" },
};

const categories: WorklistItem["category"][] = [
  "customer_waiting",
  "leads",
  "deals_at_risk",
  "meetings",
  "tasks",
  "decisions",
  "relationships",
];
const crowded = categories.flatMap((category) =>
  [1, 2].map((n) => ({
    ...taskRow(`${category}-${n}`, "Send revised pricing"),
    category,
  })),
);

// Every lane in the agenda: the line wraps and the dial keeps its place.
export const LongAgenda: Story = {
  args: {
    ...Briefed.args,
    day: {
      ...readingsDay({}, crowded),
      focus: { items: crowded, total: crowded.length, urgent_remaining: 0 },
    },
  },
  play: Briefed.play,
};
export const LongAgendaPhone: Story = { ...LongAgenda, tags: ["uat-phone"] };

// The weekly's head: the report's week over its days, then when it was frozen
// and what the counts say.
export const Weekly: Story = {
  args: {
    ...CompleteAgenda.args,
    view: "weekly",
    week: firstWeek,
    controls: <BriefDials address={{ view: "weekly" }} onChange={noop} />,
  },
  play: Briefed.play,
};
export const WeeklyPhone: Story = { ...Weekly, tags: ["uat-phone"] };
