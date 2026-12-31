// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { suggestion } from "../../testing/dealsuggestion.fixture";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanySuggestions } from "./dealsuggestion.found";

const meta: Meta<typeof CompanySuggestions> = {
  title: "Records/Company 360/Found deals",
  component: CompanySuggestions,
};
export default meta;
type Story = StoryObj<typeof CompanySuggestions>;

const frame = (deal: GrantSpec["deal"]): Story => ({
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal, company: ["read"] }),
      "GET /deal-suggestions": () =>
        jsonResponse({ data: [suggestion], page: { has_more: false } }),
    });
    return (
      <StoryProviders>
        <div
          style={{ background: "var(--aiLight)", padding: "var(--space-4)" }}
        >
          <CompanySuggestions companyId={suggestion.company_id} />
        </div>
      </StoryProviders>
    );
  },
});

export const ToAnswer: Story = {
  ...frame(["read", "create", "update"]),
  play: async ({ canvasElement }) => {
    // state: the dismiss answer opens its dialog, whose verb stays filled
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Not a deal" }),
    );
    const dialog = await within(document.body).findByRole("dialog");
    await expect(dialog.querySelector(".btn-primary")).not.toBeNull();
  },
};

/** A reader who may not open a deal sees what was found, and no answer. */
export const ReadOnly: Story = frame(["read"]);

export const Phone: Story = {
  ...frame(["read", "create", "update"]),
  globals: { viewport: { value: "phone" } },
};
