// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { company } from "../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { CompanyPeekLink } from "./companypeek";

// The company a record belongs to, as the link in its head. Hover or focus
// opens a card with the company's lifecycle and what it does.

function peekOf(over: Partial<typeof company>) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"] }),
      [`GET /companies/${company.id}`]: () =>
        jsonResponse({
          ...company,
          status: "customer",
          address: { city: "Stuttgart" },
          ...over,
        }),
    });
    return (
      <StoryProviders>
        <CompanyPeekLink companyId={company.id} />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Records/Record 360/Company peek",
  component: CompanyPeekLink,
  parameters: { layout: "padded" },
  args: { companyId: company.id },
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the card opens only on keyboard focus
    // The link replaces its placeholder once the company reads, so focus waits for it.
    await within(canvasElement).findByRole("link", {
      name: company.display_name,
    });
    await userEvent.tab();
    await within(document.body).findByRole("region", {
      name: company.display_name,
    });
  },
} satisfies Meta<typeof CompanyPeekLink>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Customer: Story = { render: peekOf({}) };

export const Archived: Story = {
  render: peekOf({ archived_at: "2026-09-01T08:00:00Z" }),
};
