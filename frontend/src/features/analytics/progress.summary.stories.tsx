// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { sellerMarch, sellerMarchSummary } from "./progress.fixtures";
import { ProgressSummary } from "./progress.summary";

const meta: Meta<typeof ProgressSummary> = {
  title: "Records/Reports/Progress summary",
  component: ProgressSummary,
  parameters: { layout: "padded" },
  args: {
    ask: {
      period: "month",
      year: 2026,
      month: 3,
      scope: { kind: "owner", id: sellerMarch.scope.id ?? "" },
    },
    progress: sellerMarch,
  },
};
export default meta;
type Story = StoryObj<typeof ProgressSummary>;

const answering = (answer: () => Response): Story["decorators"] => [
  (Story) => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "POST /analytics/progress/summary": answer,
    });
    return (
      <StoryProviders>
        <Story />
      </StoryProviders>
    );
  },
];

export const Written: Story = {
  decorators: answering(() => jsonResponse(sellerMarchSummary)),
};

export const NotAnswered: Story = {
  decorators: answering(() =>
    jsonResponse({ title: "Server error", status: 500 }, 500),
  ),
};
