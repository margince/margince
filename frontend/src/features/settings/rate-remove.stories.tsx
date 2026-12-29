// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { RemoveFxRateDialog } from "./rate-remove";

// The question asked before a currency leaves the rate sheet: deals in it read
// as unconverted afterwards.

function story() {
  installFetchStub({
    "DELETE /fx-rates/{from}": () => jsonResponse(null, 204),
  });
  return (
    <StoryProviders>
      <RemoveFxRateDialog
        row={{
          from_currency: "USD",
          to_currency: "EUR",
          rate: "0.9200000000",
          effective_date: "2026-07-23",
        }}
        onClose={() => {}}
      />
    </StoryProviders>
  );
}

const meta: Meta<typeof RemoveFxRateDialog> = {
  title: "Settings/Company/Company profile/Remove a currency rate",
  component: RemoveFxRateDialog,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof RemoveFxRateDialog>;

export const Default: Story = { render: story };
export const Dark: Story = { render: story, globals: { theme: "dark" } };
