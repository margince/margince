// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { VCardImportReport } from "./vcardimport.report";

type Report = components["schemas"]["VCardImportReport"];

// Every outcome, an outcome this build has no name for, a held lead and a
// card that replaced a value, whose fields open on arrival.
const MIXED: Report = JSON.parse(
  JSON.stringify({
    results: [
      {
        index: 0,
        full_name: "Ada Lovelace",
        outcome: "created",
        contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a701",
        fields: [
          { field: "name", value: "Ada Lovelace", action: "imported" },
          {
            field: "email",
            value: "ada@analytical.example",
            action: "imported",
          },
          { field: "phone", value: "+49301234567", action: "imported" },
          { field: "mobile_phone", action: "not_in_card" },
          { field: "address", action: "not_in_card" },
        ],
      },
      {
        index: 1,
        full_name: "Grace Hopper",
        outcome: "updated",
        contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a702",
        fields: [
          { field: "name", value: "Grace Hopper", action: "kept" },
          { field: "title", value: "Rear Admiral", action: "replaced" },
          { field: "company_name", value: "Navy", action: "kept" },
          { field: "website", action: "not_in_card" },
        ],
      },
      {
        index: 2,
        full_name: "Alan Turing",
        outcome: "needs_review",
        contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a703",
      },
      { index: 3, full_name: "Katherine Johnson", outcome: "proposed" },
      {
        index: 4,
        full_name: "Vera Card",
        outcome: "skipped",
        reason: "This card names somebody who is already a lead.",
        lead_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a704",
      },
      {
        index: 5,
        full_name: "Hedy Lamarr",
        outcome: "quarantined",
      },
    ],
    staged_for_review: 2,
  }),
);

const FROM_PHOTO: Report = {
  results: [
    { index: 0, full_name: "Katherine Johnson", outcome: "proposed" },
    { index: 1, full_name: "Dorothy Vaughan", outcome: "proposed" },
    {
      index: 2,
      full_name: "Mary Jackson",
      outcome: "skipped",
      reason: "The card’s email already belongs to a contact.",
    },
  ],
  staged_for_review: 2,
};

function show(report: Report, machineRead = false) {
  installFetchStub({
    "GET /me": meRoute({
      contact: ["read", "create", "update"],
      import_run: ["read", "create", "update"],
    }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: "35rem" }}>
        <VCardImportReport report={report} machineRead={machineRead} />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof VCardImportReport> = {
  title: "Patterns/vCard import report",
  component: VCardImportReport,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof VCardImportReport>;

export const MixedOutcomes: Story = { render: () => show(MIXED) };

export const MixedOutcomesDark: Story = {
  ...MixedOutcomes,
  globals: { theme: "dark" },
};

export const MixedOutcomesPhone: Story = {
  ...MixedOutcomes,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A photo's cards wait on approvals a model's reading proposed.
export const StagedFromPhoto: Story = { render: () => show(FROM_PHOTO, true) };

export const NoCards: Story = {
  render: () => show({ results: [], staged_for_review: 0 }),
};
