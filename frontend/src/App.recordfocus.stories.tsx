// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { RecordFocusCardHost } from "./App.recordfocus";
import { useRecordFocusCard } from "./lib/recordfocuscard";
import { DEAL_ID, dealFocusRoutes } from "./testing/recordfocuscard";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "./testing/story-utils";

const meta: Meta = {
  title: "Records/Deal 360/Focus card from the shell",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function Surface() {
  return useRecordFocusCard()?.({ kind: "deal", id: DEAL_ID });
}

export const DealCard: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      ...dealFocusRoutes(),
    });
    return (
      <StoryProviders>
        <RecordFocusCardHost>
          <div style={{ maxInlineSize: "34rem" }}>
            <Surface />
          </div>
        </RecordFocusCardHost>
      </StoryProviders>
    );
  },
};
