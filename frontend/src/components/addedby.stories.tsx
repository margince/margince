// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { FieldGrid, FieldRow } from "../design-system/fieldgrid";
import { en } from "../i18n/en";
import type { AddedByRecord } from "../lib/addedby";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { AddedBy } from "./addedby";

const READER = meFixture({}).user.id;
const LENA = "0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a70";

// One row per channel a record arrives by, as the Added by row reads it.
const RECORDS: readonly (readonly [string, AddedByRecord])[] = [
  [
    "Typed in by the reader",
    { source: "manual", captured_by: `human:${READER}` },
  ],
  [
    "Typed in by a colleague",
    { source: "manual", captured_by: `human:${LENA}` },
  ],
  [
    "Imported by the reader",
    { source: "import", captured_by: `human:${READER}` },
  ],
  [
    "Imported from a named upload",
    {
      source: "mirror:csv:pipedrive-export:contact:p-9",
      captured_by: `human:${LENA}`,
    },
  ],
  [
    "Carried over with its author",
    {
      source: "import",
      captured_by: `human:${READER}`,
      author: { display_name: "Mutaz Suleiman", via: "hubspot" },
    },
  ],
  ["Web form", { source: "webform", web_form_name: "Contact us" }],
  ["Mail capture", { source: "capture", captured_by: "connector:gmail:u-1" }],
  ["Integration", { source: "api", source_system: "hubspot" }],
  ["Automation", { source: "automation", captured_by: "system:lead_sla_scan" }],
  [
    "An agent for a colleague",
    {
      source: "manual",
      captured_by: "agent:0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a69",
      created_by: {
        actor_type: "agent",
        actor_id: "agent:0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a69",
        agent_client: "Claude",
        on_behalf_of_name: "Anna Weber",
      },
    },
  ],
];

function EveryChannel() {
  installFetchStub({
    "GET /me": () => jsonResponse(meFixture({})),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: LENA, display_name: "Lena Fischer" }] }),
  });
  return (
    <StoryProviders>
      <FieldGrid>
        {RECORDS.map(([label, record]) => (
          <FieldRow key={label} label={label}>
            <AddedBy record={record} />
          </FieldRow>
        ))}
      </FieldGrid>
    </StoryProviders>
  );
}

const meta: Meta<typeof AddedBy> = {
  title: "Patterns/Added by",
  component: AddedBy,
};
export default meta;
type Story = StoryObj<typeof AddedBy>;

export const Channels: Story = {
  render: () => <EveryChannel />,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the import's aside opens over the page from its value
    const canvas = within(canvasElement);
    await expect(
      await canvas.findByText(en["trust.addedByYouTyped"]),
    ).toBeVisible();
    await expect(
      await canvas.findByText("Lena Fischer, typed in"),
    ).toBeVisible();
    // The upload is the aside's to name; the value says who and how.
    await userEvent.click(
      await canvas.findByRole("button", { name: "Lena Fischer, by import" }),
    );
    await expect(
      await within(document.body).findByText(
        "From the import “pipedrive-export”",
      ),
    ).toBeVisible();
  },
};
