// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import { ListTable } from "./listtable";

// A generic component takes no `component` here: Storybook would have to infer
// `Row` from nothing to derive the args table.
const meta: Meta = {
  title: "Components/Text and data display/List table narrow columns",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type DealRow = {
  id: string;
  name: string;
  stage: string;
  owner: string;
  created: string;
};

const LISTED: readonly DealRow[] = Array.from({ length: 5 }, (_, index) => ({
  id: `d${index + 1}`,
  name: `Kraftwerk-solutions ${index + 20} – Expansion EMEA`,
  stage: index % 2 === 0 ? "Proposal" : "Negotiation",
  owner: index % 2 === 0 ? "Lars Weber" : "Mia Brandt",
  created: "11 Dec 2026",
}));

function Deals({ width }: Readonly<{ width: number }>) {
  return (
    <div style={{ inlineSize: width }}>
      <ListTable<DealRow>
        rows={[...LISTED]}
        columns={[
          {
            key: "name",
            header: "Name",
            fixed: true,
            holds: "longName",
            cell: (row) => row.name,
          },
          { key: "stage", header: "Stage", cell: (row) => row.stage },
          {
            key: "owner",
            header: "Owner",
            holds: "colleague",
            narrowHidden: true,
            cell: (row) => row.owner,
          },
          {
            key: "created",
            header: "Created",
            holds: "date",
            narrowHidden: true,
            cell: (row) => row.created,
          },
        ]}
        rowKey={(row) => row.id}
        unit="deals"
      />
    </div>
  );
}

// The box is measured after the first paint, so the headers settle a frame on.
const settlesOn = (canvasElement: HTMLElement, expected: readonly string[]) =>
  waitFor(() =>
    expect(
      within(canvasElement)
        .getAllByRole("columnheader")
        .map((cell) => cell.textContent),
    ).toEqual(expected),
  );

/** Room for every default column: all four are drawn. */
export const RoomForAll: Story = {
  render: () => <Deals width={1100} />,
  play: async ({ canvasElement }) => {
    // browser: layout, the measured box has room for Owner and Created
    await settlesOn(canvasElement, ["Name", "Stage", "Owner", "Created"]);
  },
};

/** Too narrow: Created, then Owner, start unticked, so the table does not
 * scroll sideways. */
export const CrowdedOut: Story = {
  render: () => <Deals width={440} />,
  play: async ({ canvasElement }) => {
    // browser: layout, the measured box is too narrow for Owner and Created
    await settlesOn(canvasElement, ["Name", "Stage"]);
  },
};
