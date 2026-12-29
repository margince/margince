// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor } from "storybook/test";
import { announceAddressChanged } from "../../lib/router";
import {
  narratedWeek,
  PRIOR_WEEK_START,
  WEEK_START,
} from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefScreen } from "./brief";

const meta: Meta<typeof BriefScreen> = {
  title: "Shell/Home/Weekly page",
  component: BriefScreen,
  beforeEach: () => {
    const before = globalThis.location.hash;
    globalThis.location.hash = "#/home?view=weekly";
    announceAddressChanged();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /weekly-reviews": () =>
        jsonResponse({ weeks: [WEEK_START, PRIOR_WEEK_START] }),
      "GET /weekly-reviews/latest": () => jsonResponse(narratedWeek),
      "GET /weekly-plans/current": () =>
        jsonResponse({
          id: "p1",
          local_week_start: "2026-07-06",
          status: "open",
          commitments: [
            {
              id: "c1",
              label: "Call the Aster buyer back",
              state: "open",
              position: 1,
              due_on: "2026-07-09",
              help_requested: null,
              manager_response: null,
              manager_user_id: null,
              responded_at: null,
              completed_at: null,
            },
          ],
        }),
    });
    return () => {
      globalThis.location.hash = before;
      announceAddressChanged();
    };
  },
  render: () => (
    <StoryProviders>
      <BriefScreen />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof BriefScreen>;

/** The masthead, the report and the foot share one sheet and its two edges. */
export const OneSheet: Story = {
  play: async ({ canvasElement }) => {
    // browser: layout, the report starts and ends with the masthead's rules
    const box = (selector: string) => {
      const found = canvasElement.querySelector(selector);
      if (!found) throw new Error(`the weekly drew no ${selector}`);
      return found.getBoundingClientRect();
    };
    await waitFor(() => box(".brief-weekly-page"));
    const head = box(".daily-head");
    for (const part of [".brief-weekly-page", ".daily-colophon"]) {
      await expect(Math.abs(box(part).left - head.left)).toBeLessThan(1);
      await expect(Math.abs(box(part).right - head.right)).toBeLessThan(1);
    }
  },
};
export const OneSheetDark: Story = { globals: { theme: "dark" } };
export const OneSheetPhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
};
