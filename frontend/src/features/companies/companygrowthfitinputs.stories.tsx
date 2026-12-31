// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { GrowthFitInputs } from "./companygrowthfitinputs";

// The inputs that do not count toward the fit: missing, or out of date.

const meta: Meta = {
  title: "Records/Company 360/Growth fit inputs",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Company = components["schemas"]["Company"];
type DataCompleteness = components["schemas"]["DataCompleteness"];

const company: Company = {
  id: "o-1",
  writable: true,
  display_name: "Brandt Automotive GmbH",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const completeness: DataCompleteness = {
  present: 2,
  expected: 7,
  needed: 4,
  inputs: [
    { input: "offer_summary", present: false },
    { input: "icp", present: true },
    { input: "industry", present: false },
    { input: "buying_center", present: false },
    { input: "buying_intents", present: true },
    { input: "employee_range", present: false },
    { input: "technology", present: false },
  ],
  missing: [
    "offer_summary",
    "industry",
    "buying_center",
    "employee_range",
    "technology",
  ],
};

const offering = {
  field: "offer_summary",
  value:
    "Electric delivery vans, fleet charging points and the planning software " +
    "that routes both, sold to regional logistics firms as one yearly contract " +
    "with service, spare parts and driver training included in the price.",
  source: "site_read",
  version: 1,
  updated_at: "2026-02-01T09:00:00Z",
};

const technology = {
  id: "f-1",
  category: "signal",
  field: "technology",
  value: "SAP S/4HANA",
  source: "extracted",
  version: 1,
  updated_at: "2026-02-01T09:00:00Z",
};

function Inputs({
  aged = false,
  unread = false,
  writable = true,
}: Readonly<{ aged?: boolean; unread?: boolean; writable?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /companies/o-1/profile-fields": () =>
      unread
        ? jsonResponse({ title: "Unavailable", status: 403 }, 403)
        : jsonResponse({ data: aged ? [offering] : [] }),
    "GET /companies/o-1/facts": () =>
      jsonResponse({ data: aged ? [technology] : [] }),
  });
  return (
    <StoryProviders>
      <div style={{ containerType: "inline-size" }}>
        <GrowthFitInputs
          company={{ ...company, writable }}
          completeness={completeness}
        />
      </div>
    </StoryProviders>
  );
}

export const Missing: Story = { render: () => <Inputs /> };

/** An aged value keeps its text and asks for a verdict. */
export const OutOfDate: Story = { render: () => <Inputs aged /> };

export const OutOfDatePhone: Story = { ...OutOfDate, tags: ["uat-phone"] };

/** The profile read failed, so its inputs may be missing or out of date. */
export const Unread: Story = { render: () => <Inputs unread /> };

export const ReadOnly: Story = {
  render: () => <Inputs aged writable={false} />,
};
