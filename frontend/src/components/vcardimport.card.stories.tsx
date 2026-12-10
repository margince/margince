// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import { StoryProviders } from "../testing/story-utils";
import { CardRow } from "./vcardimport.card";

type Card = components["schemas"]["VCardImportResult"];

const WRITTEN: Card = {
  index: 0,
  full_name: "Ada Lovelace",
  outcome: "updated",
  contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a701",
  fields: [
    { field: "email", value: "ada@analytical.example", action: "imported" },
    { field: "phone", value: "+44 20 7946 0000", action: "imported" },
    { field: "title", value: "Analyst", action: "kept" },
    { field: "website", action: "not_in_card" },
  ],
};

const REPLACED: Card = {
  index: 1,
  full_name: "Grace Hopper",
  outcome: "updated",
  contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a702",
  fields: [
    { field: "title", value: "Rear Admiral", action: "replaced" },
    { field: "email", value: "grace@navy.example", action: "imported" },
    { field: "mobile_phone", action: "not_in_card" },
  ],
};

const HELD_LEAD: Card = {
  index: 2,
  full_name: "Alan Turing",
  outcome: "skipped",
  lead_id: "lead-7",
  reason: "A live lead already holds this email.",
};

const RESEMBLES: Card = {
  index: 3,
  full_name: "Hedy Lamarr",
  outcome: "needs_review",
  reason: "Resembles an existing contact.",
};

function show(cards: readonly Card[]) {
  return (
    <StoryProviders>
      <ul className="vcard-import-report" style={{ maxWidth: "35rem" }}>
        {cards.map((card) => (
          <CardRow key={card.index} card={card} />
        ))}
      </ul>
    </StoryProviders>
  );
}

const meta: Meta<typeof CardRow> = {
  title: "Patterns/vCard import card",
  component: CardRow,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof CardRow>;

// A card with fields shows its tally on the line and keeps them folded.
export const Written: Story = { render: () => show([WRITTEN]) };

// A replaced value arrives open, under the name column.
export const ReplacedOpen: Story = { render: () => show([REPLACED]) };

// Rows with and without a toggle keep one set of columns.
export const MixedRows: Story = {
  render: () => show([WRITTEN, REPLACED, HELD_LEAD, RESEMBLES]),
};

export const MixedRowsDark: Story = {
  ...MixedRows,
  globals: { theme: "dark" },
};

export const MixedRowsPhone: Story = {
  ...MixedRows,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
