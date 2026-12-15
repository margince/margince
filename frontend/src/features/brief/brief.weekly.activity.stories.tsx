// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { Panel } from "../../design-system/panel";
import { en } from "../../i18n/en";
import {
  busyWeek,
  emptyWeek,
  quietWeek,
} from "../../testing/brief.weekfixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { WeekZoom } from "./brief.weekly.activity";

const meta: Meta<typeof WeekZoom> = {
  title: "Shell/Home/Week day by day",
  component: WeekZoom,
  decorators: [
    (Story) => {
      installFetchStub({});
      return (
        <StoryProviders>
          <Panel title={en["brief.weekly.zoom.title"]}>
            <Story />
          </Panel>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof WeekZoom>;

const label = (week: string) =>
  en["brief.weekly.zoom.label"].replace("{week}", week);

// A line no taller than this is the one sentence, never a plot.
const ONE_LINE_MAX_PX = 64;

/** A won, a lost and a moved deal over the rep's emails, calls and meetings. */
export const Busy: Story = {
  args: { review: busyWeek },
  play: async ({ canvasElement }) => {
    // browser: layout, the key names both halves over a drawn week
    const line = within(canvasElement).getByRole("group", {
      name: label("29 Jun"),
    });
    await expect(line).toHaveTextContent(en["standing.week.outcomes"]);
    await expect(line).toHaveTextContent(en["standing.week.work"]);
    const stage = line.querySelector(".standing-timeline-stage");
    await expect(stage?.getBoundingClientRect().width ?? 0).toBeGreaterThan(0);
  },
};
export const BusyPhone: Story = { ...Busy, tags: ["uat-phone"] };
export const BusyDark: Story = { ...Busy, globals: { theme: "dark" } };

/** A little work and nothing decided: the wave alone, the top half empty. */
export const Quiet: Story = { args: { review: quietWeek } };

/** Nothing logged: one line in place of the plot. */
export const Empty: Story = {
  args: { review: emptyWeek },
  play: async ({ canvasElement }) => {
    // browser: layout, one line stands where the plot would
    const line = within(canvasElement).getByRole("group", {
      name: label("29 Jun"),
    });
    await expect(line).toHaveTextContent(
      en["brief.weekly.zoom.empty"].replace("{week}", "29 Jun"),
    );
    await expect(line.getBoundingClientRect().height).toBeLessThanOrEqual(
      ONE_LINE_MAX_PX,
    );
  },
};
export const EmptyPhone: Story = { ...Empty, tags: ["uat-phone"] };
