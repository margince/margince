// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";

import { RowTags } from "./rowtags";
import type { TagTone } from "./tagpill";

// The list-row counterpart to the record panel's strip. Two words rather than
// the panel's four, because this one shares its row with every other column —
// and it never wraps, since a cell that grows a second line pushes every row
// below it down.

const meta: Meta<typeof RowTags> = {
  title: "Components/Labels/Row tags",
  component: RowTags,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof RowTags>;

const tag = (id: string, name: string, color?: TagTone) => ({
  tag_id: id,
  name,
  color: color ?? null,
});

/** The common row: one or two words, drawn whole. */
export const WithinTheCap: Story = {
  render: () => <RowTags tags={[tag("t-1", "Key Account", "amber")]} />,
};

/** Past the cap the rest are counted, and named in the title so a reader is
 * given an answer rather than a puzzle. */
export const Overflowing: Story = {
  render: () => (
    <RowTags
      tags={[
        tag("t-1", "Key Account", "amber"),
        tag("t-2", "Churn Risk", "rose"),
        tag("t-3", "EV programme", "teal"),
        tag("t-4", "DACH", "slate"),
      ]}
    />
  ),
};

/** A row with no tags draws NOTHING. A per-row empty state would repeat one
 * sentence fifty times down a page. */
export const NoTags: Story = {
  render: () => <RowTags tags={[]} />,
};

/** In a column narrower than the strip, the words fold into an ellipsis and the
 * count stays whole. So a reader can see every control they can tab to. */
export const FoldedToFit: Story = {
  render: () => (
    <div style={{ inlineSize: 200, overflow: "hidden", whiteSpace: "nowrap" }}>
      <RowTags
        tags={[
          tag("t-1", "Key Account Management", "amber"),
          tag("t-2", "Trade fair follow-up", "rose"),
          tag("t-3", "EV programme", "teal"),
        ]}
      />
    </div>
  ),
};
