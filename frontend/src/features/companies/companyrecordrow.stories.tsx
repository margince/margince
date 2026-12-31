// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Chapter, Chapters } from "../../design-system/chapter";
import { Landmark, Lock } from "../../design-system/icons";
import { StoryProviders } from "../../testing/story-utils";
import { RecordRow } from "./companyrecordrow";

const meta: Meta<typeof RecordRow> = {
  title: "Records/Company 360/Record row",
  component: RecordRow,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof RecordRow>;

export const Rows: Story = {
  render: () => (
    <StoryProviders>
      <Chapters>
        <Chapter id="co-record" title="Record keeping">
          <RecordRow icon={<Landmark />} title="Legal name">
            Brandt Automotive GmbH
          </RecordRow>
          <RecordRow
            icon={<Lock />}
            title="Vertrauliche Geschäftskorrespondenz"
          >
            {"A value long enough to wrap. ".repeat(6)}
          </RecordRow>
        </Chapter>
      </Chapters>
    </StoryProviders>
  ),
};

export const RowsPhone: Story = {
  ...Rows,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
