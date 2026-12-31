// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { expectTextFits } from "../testing/unbrokentext";
import { RecordLinkChips, RecordLinks } from "./recordlinks";

const meta: Meta<typeof RecordLinkChips> = {
  title: "Patterns/Record link chips",
  component: RecordLinkChips,
};
export default meta;
type Story = StoryObj<typeof RecordLinkChips>;

const LONG_CONTACT = "Maximilian Konstantinopoulou-Wertheimer";

const NAMES: Record<string, string> = {
  "deal-1": "Weber renewal 2027",
  "co-1": "Weber GmbH",
  "c-1": LONG_CONTACT,
};

const namesRoutes = {
  "GET /me": meRoute({}),
  "GET /records/references": (_body: unknown, url: URL) =>
    jsonResponse({
      data: url.searchParams.getAll("id").map((id) => ({
        id,
        name: NAMES[id] ?? null,
        archived: false,
        logo: null,
      })),
    }),
};

// In a list row's second line: the face or the icon parts the names.
export const MarkedLine: Story = {
  render: () => {
    installFetchStub(namesRoutes);
    return (
      <StoryProviders>
        <p style={{ font: "var(--fontBodySmall)" }}>
          <RecordLinks
            marked
            links={[
              { entity_type: "contact", entity_id: "c-1" },
              { entity_type: "deal", entity_id: "deal-1" },
              { entity_type: "company", entity_id: "co-1" },
            ]}
          />
        </p>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: each name is a link of its own once it is read
    const canvas = within(canvasElement);
    await canvas.findByRole("link", { name: LONG_CONTACT });
    await canvas.findByRole("link", { name: "Weber GmbH" });
  },
};

// The task panel's records line: a deal by its icon, a company and a contact
// by their faces. The contact's long name wraps inside the line.
export const TaskRecordsPhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
  render: () => {
    installFetchStub(namesRoutes);
    return (
      <StoryProviders>
        <div
          data-records
          style={{ display: "flex", flexWrap: "wrap", gap: "var(--space-2)" }}
        >
          <RecordLinkChips
            links={[
              { entity_type: "deal", entity_id: "deal-1" },
              { entity_type: "company", entity_id: "co-1" },
              { entity_type: "contact", entity_id: "c-1" },
            ]}
          />
        </div>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout, a long contact name wraps inside the records line
    const line = canvasElement.querySelector("[data-records]");
    const contact = await within(canvasElement).findByRole("link", {
      name: LONG_CONTACT,
    });
    if (!line) throw new Error("no records line");
    await expectTextFits(contact, line.getBoundingClientRect());
  },
};
