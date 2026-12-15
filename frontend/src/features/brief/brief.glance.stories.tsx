// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, waitFor, within } from "storybook/test";
import { en } from "../../i18n/en";
import type { WorklistItem } from "../../lib/worklisttypes";
import {
  readingsDay,
  taskRow,
  waitingEmailRow,
} from "../../testing/brief.fixtures";
import {
  busyWeek,
  emptyWeek,
  quietWeek,
  TEAM_NORD,
  teamWeek,
} from "../../testing/brief.weekfixtures";
import { expectDialPlacement } from "../../testing/briefheadchecks";
import { meFixture, READS_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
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

const fill = (key: keyof typeof en, values: Record<string, string>) =>
  Object.entries(values).reduce(
    (text, [name, value]) => text.replace(`{${name}}`, value),
    String(en[key]),
  );

// About 200px tall on a phone, with room for a sentence that wraps once more.
const PHONE_HEAD_MAX_PX = 240;

/** The sentence under the title, and the switch ending the meta line. */
async function expectWeeklyHead(canvasElement: HTMLElement, sentence: string) {
  const canvas = within(canvasElement);
  await waitFor(() =>
    expect(canvas.getByTestId("glance-sentence")).toHaveTextContent(sentence),
  );
  const head = canvas.getByTestId("brief-glance");
  const meta = head.querySelector(".home-meta > span")?.getBoundingClientRect();
  if (!meta) throw new Error("the head drew no meta line");
  const dial = canvas
    .getByRole("group", { name: en["brief.view.label"] })
    .getBoundingClientRect();
  const middle = dial.top + dial.height / 2;
  await expect(middle).toBeGreaterThan(meta.top - dial.height / 2);
  await expect(middle).toBeLessThan(meta.bottom + dial.height / 2);
  await expect(dial.left).toBeGreaterThanOrEqual(meta.right);
  if (globalThis.matchMedia("(max-width: 700px)").matches)
    await expect(head.getBoundingClientRect().height).toBeLessThanOrEqual(
      PHONE_HEAD_MAX_PX,
    );
}

function weeklyAt(hash: string) {
  return (Story: () => ReactNode) => {
    globalThis.location.hash = hash;
    return <Story />;
  };
}

const READ_ON = new Date("2026-07-06T09:00:00Z");

// Weekly's head in Today's shape. The meta line holds the week, its report and
// the dials; a serif title and one sentence follow.
export const WeeklyBusy: Story = {
  args: {
    ...CompleteAgenda.args,
    now: READ_ON,
    view: "weekly",
    week: busyWeek,
    controls: <BriefDials address={{ view: "weekly" }} onChange={noop} />,
  },
  decorators: [weeklyAt("#/home?view=weekly")],
  play: async ({ canvasElement }) => {
    // browser: layout, the switch ends the meta line and the sentence follows the title
    await expectWeeklyHead(
      canvasElement,
      `${fill("brief.week.won_other", { count: "3" })} ${fill("brief.week.carryPromises_one", { count: "1" })}`,
    );
  },
};
export const WeeklyQuiet: Story = {
  ...WeeklyBusy,
  args: { ...WeeklyBusy.args, week: quietWeek },
  play: async ({ canvasElement }) => {
    // browser: layout, the switch ends the meta line and the sentence follows the title
    await expectWeeklyHead(
      canvasElement,
      fill("brief.week.met_one", { count: "1" }),
    );
  },
};
export const WeeklyEmpty: Story = {
  ...WeeklyBusy,
  args: { ...WeeklyBusy.args, week: emptyWeek },
  play: async ({ canvasElement }) => {
    // browser: layout, the switch ends the meta line and the sentence follows the title
    await expectWeeklyHead(canvasElement, en["brief.week.beforeHistory"]);
  },
};
export const WeeklyPhone: Story = { ...WeeklyBusy, tags: ["uat-phone"] };
export const WeeklyDark: Story = {
  ...WeeklyBusy,
  globals: { theme: "dark" },
};

// A team's week: the team's name in the title and its counts in the sentence.
export const WeeklyTeam: Story = {
  args: {
    ...WeeklyBusy.args,
    week: undefined,
    controls: (
      <BriefDials
        address={{ view: "weekly", team: TEAM_NORD }}
        onChange={noop}
      />
    ),
  },
  decorators: [
    weeklyAt(`#/home?view=weekly&team=${TEAM_NORD}`),
    (Story) => {
      installFetchStub({
        "GET /me": () =>
          jsonResponse({
            ...meFixture({ allow: READS_RECORDS }),
            teams: [TEAM_NORD],
            team_week: "every_team",
          }),
        "GET /teams": () =>
          jsonResponse({
            data: [{ id: TEAM_NORD, name: "Nord" }],
            page: { next_cursor: null, has_more: false },
          }),
        "GET /weekly-reviews/team": () => jsonResponse(teamWeek),
      });
      return <Story />;
    },
  ],
  play: async ({ canvasElement }) => {
    // browser: layout, the switch ends the meta line and the sentence follows the title
    await expectWeeklyHead(
      canvasElement,
      fill("teamweekly.outcomes", {
        won: "3",
        lost: "1",
        moved: "5",
        leads: "10",
      }),
    );
    await expect(
      within(canvasElement).getByRole("heading", { level: 1 }),
    ).toHaveTextContent(fill("brief.weekly.hello", { name: "Nord" }));
  },
};
export const WeeklyTeamPhone: Story = { ...WeeklyTeam, tags: ["uat-phone"] };
