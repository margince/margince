// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { company, company360 } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyOverviewStack } from "./companies.overview";

// The company Overview tab: the Focus card and the cards under it, or, for an
// archived account, why the tab is bare.

type Company = components["schemas"]["Company"];

const meta = {
  title: "Records/Company 360/Overview tab",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

function render(shown: Company) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"], activity: ["read", "create"] }),
      [`GET /companies/${company.id}/finance-summary`]: () =>
        jsonResponse({ company_id: company.id, state: "no_connection" }),
    });
    return (
      <StoryProviders>
        <CompanyOverviewStack
          company={shown}
          view={{ ...company360, company: shown }}
          loading={false}
          failed={false}
          onOpenRecord={() => undefined}
          onOpenEmail={() => undefined}
          onOpenTasks={() => undefined}
          onOpenTask={() => undefined}
          onLogActivity={() => undefined}
          onDraftTo={() => undefined}
          onOpenTab={() => undefined}
        />
      </StoryProviders>
    );
  };
}

export const Live: Story = { render: render(company) };

export const Archived: Story = {
  render: render({ ...company, archived_at: "2026-08-01T09:00:00Z" }),
};
