// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  ChannelReplyHost,
  PANE_DEAL,
  stubPaneComposer,
} from "../testing/composepane-story";
import { jsonResponse, StoryProviders } from "../testing/story-utils";
import { DealSummary } from "./dealsummary";

// The deal's facts alone, for a pane that draws its own heading.

const meta: Meta = {
  title: "Patterns/Deal summary",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

/** The deal read answers: its facts list under the pane's heading. */
export const WithFacts: Story = {
  render: () => {
    stubPaneComposer({
      "GET /pipelines": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ChannelReplyHost>
          <DealSummary id={PANE_DEAL} />
        </ChannelReplyHost>
      </StoryProviders>
    );
  },
};
