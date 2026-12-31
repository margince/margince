// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { AccessPreviewPanel } from "./accesspreview";

// What a role reads and changes, as the invite form and the roles page say it.

const meta: Meta = {
  title: "Settings/People/Members/Access preview",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const ROLE: ComponentProps<typeof AccessPreviewPanel>["role"] = "rep";
const EDITS = { create: true, read: true, update: true, delete: false };
const READS = { create: false, read: true, update: false, delete: false };

function preview(answer: Readonly<Record<string, unknown>>) {
  return () => {
    installFetchStub({
      "GET /users/access-preview": () => jsonResponse(answer),
    });
    return (
      <StoryProviders>
        <AccessPreviewPanel role={ROLE} teamIds={["t-1"]} />
      </StoryProviders>
    );
  };
}

export const EditsTheTeamsRecords: Story = {
  render: preview({
    objects: { contact: EDITS, company: EDITS, deal: EDITS, lead: READS },
    row_scope: "team",
    seat_type: "full",
    teams: [{ id: "t-1", name: "Field sales" }],
    field_masks: [
      {
        object: "deal",
        field: "amount_minor",
        condition: "outside_write_authority",
      },
    ],
  }),
};

export const ChangesNothing: Story = {
  render: preview({
    objects: { contact: READS, company: READS },
    row_scope: "all",
    seat_type: "full",
  }),
};
