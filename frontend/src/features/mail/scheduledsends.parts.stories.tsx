// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "../../design-system/atoms";
import { SendHorizontal, TriangleAlert } from "../../design-system/icons";
import { StoryProviders } from "../../testing/story-utils";
import "./scheduledsends.css";
import { Named, RowNote } from "./scheduledsends.parts";

// A row's quiet notes, the glyph on the first line of a note that wraps.
// A row verb's name carries the message's subject.
const meta: Meta = {
  title: "Patterns/Scheduled queue row parts",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const Notes: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ maxInlineSize: "20rem" }}>
        <RowNote icon={SendHorizontal}>
          On its way out. The provider has not confirmed it yet.
        </RowNote>
        <RowNote icon={TriangleAlert} tone="warning">
          Not sent yet. Margince will try again (3 of 10 attempts made).
        </RowNote>
      </div>
    </StoryProviders>
  ),
};

export const NamedVerb: Story = {
  render: () => (
    <StoryProviders>
      <Button>
        <Named word="Reschedule" name="Reschedule: The renewal quote" />
      </Button>
    </StoryProviders>
  ),
};
