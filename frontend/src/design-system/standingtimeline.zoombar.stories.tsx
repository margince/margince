// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { ZoomBar } from "./standingtimeline.zoombar";

// The zoom over a record's timeline, with the note older rows bring. A zoom
// that shows what a narrower one does stays offered but not pressable.

const meta = {
  title: "Components/Text and data display/Standing timeline zoom bar",
  component: ZoomBar,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: { zoom: "quarter", same: {}, onZoom: () => {}, older: "done" },
} satisfies Meta<typeof ZoomBar>;
export default meta;
type Story = StoryObj<typeof meta>;

export const AllZoomsOpen: Story = {};

// A record younger than a quarter: Year and All time would show the quarter.
export const WiderZoomsMatch: Story = {
  args: { same: { year: "quarter", all: "quarter" } },
};

export const OlderRowsLoading: Story = {
  args: { zoom: "year", older: "loading" },
};

export const OlderRowsOnHistory: Story = {
  args: { zoom: "all", older: "capped" },
};

export const OlderRowsFailed: Story = {
  args: { zoom: "all", older: "failed" },
};
