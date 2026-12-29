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
import { AttachExistingDocument } from "./contractattachexisting";

const signed: components["schemas"]["Attachment"] = {
  id: "a-1",
  filename: "signed.pdf",
  title: "Signed by mail",
  category: "email_attachment",
  entity_type: "company",
  entity_id: "co-1",
  source: "upload",
  captured_by: "human:u-1",
  created_at: "2026-01-02T09:00:00Z",
};

/** The picker for paper the company already holds. */
const meta: Meta<typeof AttachExistingDocument> = {
  title: "Records/Company 360/Contract paper picker",
  component: AttachExistingDocument,
  parameters: { layout: "padded" },
  args: { companyId: "co-1", contractID: "ct-1" },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /companies/co-1/documents": () =>
        jsonResponse({ data: [signed], page: { has_more: false } }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof AttachExistingDocument>;

export const OneToPick: Story = {};
