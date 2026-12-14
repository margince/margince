// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent } from "storybook/test";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyMarks, CompanyPulse } from "./companymarks";

// The pills under an account's name: archived, lifecycle, what it is to us,
// and who may read it — one line of one height, nothing revealed on hover but
// the pressed chip's own edge.
const meta: Meta = {
  title: "Records/Company 360/Marks",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Company = components["schemas"]["Company"];

const company: Company = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  status: "customer",
  relationship_types: ["customer", "partner"],
  owner_id: "u-1",
  visibility: "workspace",
  writable: true,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
  version: 1,
};

function Marks({
  record = company,
  pulse = false,
}: Readonly<{ record?: Company; pulse?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: "u-1", display_name: "Mira Voss" }] }),
  });
  return (
    <StoryProviders>
      {pulse ? (
        <CompanyPulse company={record} reasonId="view-only-reason" />
      ) : (
        <CompanyMarks company={record} />
      )}
    </StoryProviders>
  );
}

export const Live: Story = { render: () => <Marks /> };

// Archived leads the row: a state of the record, read with its name.
export const Archived: Story = {
  render: () => (
    <Marks record={{ ...company, archived_at: "2026-07-13T00:00:00Z" }} />
  ),
};

// A private account shared with a colleague who may not change it. The View
// only pill stands in for the access chip, and its answer names the owner.
export const PrivateToAColleague: Story = {
  render: () => (
    <Marks
      pulse
      record={{ ...company, visibility: "owner", writable: false }}
    />
  ),
  play: async () => {
    // state: the popover opens from the pill, which no prop presses

    // The panel portals to the body, so it is reached through `screen`.
    await userEvent.click(
      await screen.findByRole("button", { name: /Your access/ }),
    );
    await screen.findByText(/Private to Mira Voss/);
  },
};

// A partner that also buys from us: both marks on the one record, the partner's
// kinds and stage named in its own.
export const CustomerAndPartner: Story = {
  render: () => (
    <Marks
      record={{
        ...company,
        status: "opportunity",
        partner: {
          company_id: "o-1",
          cert_status: "certified",
          partner_kinds: ["hosting", "referral"],
          relationship_stage: "contract_signed",
          stage_label: "Contract signed",
          stage_label_key: "partnerStages.builtin.contract_signed",
          created_at: "2026-06-01T08:00:00Z",
          updated_at: "2026-06-01T08:00:00Z",
        },
      }}
    />
  ),
};
