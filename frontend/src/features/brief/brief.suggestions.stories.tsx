// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { ranked } from "../../testing/brief.fixtures";
import { recordNamesRoutes } from "../../testing/recordnames.testkit";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefSuggestions } from "./brief.suggestions";

const meta: Meta<typeof BriefSuggestions> = {
  title: "Shell/Home/Stored suggestions",
  component: BriefSuggestions,
  decorators: [
    (Story) => {
      installFetchStub({
        ...recordNamesRoutes({ deal: { "d-1": "Acme rollout" } }),
        "GET /brief": () =>
          jsonResponse({
            ...ranked,
            items: [
              {
                ...ranked.items[0],
                finding: "Buyer asked to revisit rollout in November.",
              },
            ],
          }),
        "GET /deals/d-1": () =>
          jsonResponse({ id: "d-1", name: "Acme rollout" }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof BriefSuggestions>;
export const StoredRun: Story = {
  play: async ({ canvasElement }) => {
    // state: the stored run opens from its opener, which no arg presses
    const canvas = within(canvasElement);
    await canvas.findByRole("heading", { name: "1 deal suggestion" });
    await userEvent.click(
      await canvas.findByRole("button", { name: en["brief.suggestions.show"] }),
    );
    await canvas.findByRole("link", { name: "Acme rollout" });
  },
};
export const StoredRunDark: Story = {
  ...StoredRun,
  globals: { theme: "dark" },
};
export const StoredRunPhone: Story = { ...StoredRun, tags: ["uat-phone"] };

// Beside a suggestion, the deals no pass has annotated stay as a plain list.
// The line over them says no assessment was written yet.
export const NotAnnotated: Story = {
  decorators: [
    (Story) => {
      installFetchStub({
        ...recordNamesRoutes({
          deal: { "d-1": "Acme rollout", "d-2": "Globex renewal" },
        }),
        "GET /brief": () =>
          jsonResponse({
            ...ranked,
            annotated_at: null,
            items: [
              {
                ...ranked.items[0],
                finding: "Buyer asked to revisit rollout in November.",
              },
              {
                ...ranked.items[0],
                id: "i-2",
                deal_id: "d-2",
                rank: 2,
                finding: null,
              },
            ],
          }),
        "GET /deals/d-1": () =>
          jsonResponse({ id: "d-1", name: "Acme rollout" }),
        "GET /deals/d-2": () =>
          jsonResponse({ id: "d-2", name: "Globex renewal" }),
      });
      return <Story />;
    },
  ],
  play: async ({ canvasElement }) => {
    // state: the stored run opens from its opener, which no arg presses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: en["brief.suggestions.show"] }),
    );
    await canvas.findByText(en["brief.suggestions.notAnnotated"]);
    await canvas.findByRole("link", { name: "Globex renewal" });
  },
};
