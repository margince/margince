// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { announceAddressChanged } from "../../lib/router";
import { dailyDay } from "../../testing/daily.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefScreen } from "./brief";

/** Home as a whole: the morning's page, with what the shell opens over it. */
const meta: Meta<typeof BriefScreen> = {
  title: "Shell/Home/Whole page",
  component: BriefScreen,
  beforeEach: () => {
    const before = window.location.hash;
    window.location.hash = "#/home";
    announceAddressChanged();
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(dailyDay),
      "GET /activities": () =>
        jsonResponse({ data: [], page: { has_more: false } }),
    });
    return () => {
      window.location.hash = before;
      announceAddressChanged();
    };
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof BriefScreen>;

export const Morning: Story = {};
