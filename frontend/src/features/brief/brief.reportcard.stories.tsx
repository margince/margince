// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PanelBody } from "../../design-system/panel";
import { StoryProviders } from "../../testing/story-utils";
import { ReportCard } from "./brief.reportcard";

const meta: Meta<typeof ReportCard> = {
  title: "Shell/Home/Week section",
  component: ReportCard,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof ReportCard>;

/** One section of the week: a flat head as Today's panes have, then its body. */
export const Section: Story = {
  args: {
    title: "Closed deals",
    aside: <span className="t-caption">Won €96,500 · Lost €31,000</span>,
    children: (
      <PanelBody>
        <p>Fleet retrofit, won on Thursday.</p>
      </PanelBody>
    ),
  },
};
