// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { PageHeadVerbs } from "./analytics.headverbs";
import "./analytics.css";

// The verbs beside the analytics page's name. Setup lists places, so its menu
// draws words only.
const meta: Meta = {
  title: "Records/Reports/Analytics/Page head verbs",
  parameters: { layout: "padded" },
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

const noSlot = () => undefined;

export const SetupOpen: Story = {
  render: () => (
    <PageHeadVerbs
      library="reports"
      setup={["targets", "definitions", "coverage"]}
      section="overview"
      viewsSlot={noSlot}
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the Setup menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Setup" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: "Sales goals",
    });
  },
};

// Reports while its page is open, beside Setup, which marks no page.
export const ReportsOpen: Story = {
  render: () => (
    <PageHeadVerbs
      library="reports"
      setup={["targets", "definitions", "coverage"]}
      section="reports"
      viewsSlot={noSlot}
    />
  ),
};

export const ReportsOpenDark: Story = {
  ...ReportsOpen,
  globals: { theme: "dark" },
};
