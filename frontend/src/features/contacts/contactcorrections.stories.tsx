// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { EnrichedFields } from "./contactcorrections";

// The card where the page stops asserting and starts asking: what a machine
// read, the snippet it read it from, and the two verdicts a reader may record.
// Both halves of the grant boundary are here, because who may SAY something is
// a different question from who may see the evidence — and so is the editor,
// which is the only state the correction field is drawn in.

type Contact360 = components["schemas"]["Contact360"];
type ProfileField = components["schemas"]["ContactProfileField"];

const contact: components["schemas"]["Contact"] = {
  id: "p-1",
  full_name: "Dana Buyer",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
  // The server's own per-row answer, which the grant is only half of: a
  // correction writes to THIS contact, so without it every control here is
  // correctly withheld and the two editor stories render a card with nothing
  // to press. The unit fixture has carried this since the row axis landed.
  writable: true,
};

const titleRead: ProfileField = {
  field: "title",
  value: "Head of Procurement",
  evidence_snippet: "Head of Procurement, Brandt Automotive GmbH",
  source: "capture_enrich",
  captured_by: "agent:enrich",
  captured_at: "2026-08-01T08:00:00Z",
};

const view: Contact360 = {
  as_of: "2026-08-18T09:00:00Z",
  contact,
  sections_omitted: [],
  profile_fields: [titleRead],
};

const meta: Meta<typeof EnrichedFields> = {
  title: "Records/Contact 360/Corrections",
  component: EnrichedFields,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof EnrichedFields>;

function fields(allow: Parameters<typeof meRoute>[0]) {
  return () => {
    installFetchStub({ "GET /me": meRoute(allow) });
    return (
      <StoryProviders>
        <EnrichedFields contactId="p-1" view={view} />
      </StoryProviders>
    );
  };
}

const MAY_CORRECT = { contact: ["update"] as const };

// The resting card for a reader the server will admit: the reading, its
// evidence, and the two verdicts.
export const Correctable: Story = { render: fields(MAY_CORRECT) };

// The editor, which is the only state the correction field is drawn in — it
// sits beside the field's name on one line rather than filling a form column.
export const Editing: Story = {
  render: fields(MAY_CORRECT),
  play: async ({ canvasElement }) => {
    // state: the editor opens from the Edit button, which no prop presses
    const canvas = within(canvasElement);
    const user = userEvent.setup();
    await user.click(await canvas.findByRole("button", { name: "Edit" }));
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// Dark, on the editor, because the field's ground and the card's are two
// elevations a darker palette compresses toward each other.
export const EditingDark: Story = {
  globals: { theme: "dark" },
  render: fields(MAY_CORRECT),
  play: async ({ canvasElement }) => {
    // state: the editor opens from the Edit button, which no prop presses
    const canvas = within(canvasElement);
    const user = userEvent.setup();
    await user.click(await canvas.findByRole("button", { name: "Edit" }));
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// The evidence is a read and renders for anyone who can open the contact; the
// verdicts are a write, so a seat without `contact:update` gets neither button.
export const ReadOnly: Story = {
  render: fields({}),
};
