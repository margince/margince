// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Badge } from "./atoms";
import { AvatarStack } from "./avatarstack";
import { CellStack } from "./cellstack";
import { CellAside, CellGloss, CellStrip } from "./listgrid";
import { type ListColumn, ListTable } from "./listtable";

// The grid a list table draws, through the parts a column renderer takes from
// it. `CellStrip` puts a cell's values on one line; `CellGloss` is a caption
// under a figure; `CellAside` stands beside one.
const meta: Meta = {
  title: "Components/Text and data display/List grid",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Deal = { id: string; name: string; quiet: string };

const deals: Deal[] = [
  { id: "d1", name: "Fleet retrofit", quiet: "three weeks and two days" },
  { id: "d2", name: "Harbour lighting", quiet: "two days" },
  { id: "d3", name: "Depot solar", quiet: "a week" },
];

const columns: ListColumn<Deal>[] = [
  { key: "name", header: "Deal", fixed: true, cell: (deal) => deal.name },
  {
    key: "signal",
    header: "Last signal",
    numeric: true,
    cell: (deal) => (
      <CellStrip>
        <span>{deal.quiet}</span>
        <Badge tone="warning">Stalled</Badge>
      </CellStrip>
    ),
  },
];

/**
 * A strip in a numeric column. A strip ends in an ellipsis by design, so its
 * text is no figure: the column keeps its default width and the strip is cut.
 */
export const StripInANumericColumn: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "480px" }}>
        <ListTable
          rows={deals}
          columns={columns}
          rowKey={(deal) => deal.id}
          unit="deals"
        />
      </div>
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the column keeps its width and the strip is cut
    const cell = await within(canvasElement).findByRole("cell", {
      name: /three weeks and two days/,
    });
    const quiet = within(cell).getByText(/three weeks and two days/);
    await waitFor(() =>
      expect(quiet.scrollWidth).toBeGreaterThan(quiet.clientWidth),
    );
    // No floor widened the column to the text it cuts.
    await expect(cell.getBoundingClientRect().width).toBeLessThan(
      quiet.scrollWidth,
    );
  },
};

type Priced = { id: string; name: string; amount: string; base: string };

const priced: Priced[] = [
  {
    id: "d1",
    name: "Fleet retrofit",
    amount: "US$9,876,543",
    base: "About €9,123,457",
  },
  { id: "d2", name: "Harbour lighting", amount: "€72,000", base: "" },
];

/**
 * A converted amount under the deal's own. The column is as wide as the
 * figure, and the gloss wraps under it rather than widening the table.
 */
export const GlossUnderAFigure: Story = {
  name: "Gloss under a figure",
  render: () => (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "360px" }}>
        <ListTable
          rows={priced}
          columns={[
            {
              key: "name",
              header: "Deal",
              fixed: true,
              cell: (deal) => deal.name,
            },
            {
              key: "amount",
              header: "Total",
              numeric: true,
              cell: (deal) => (
                <CellStack>
                  <span>{deal.amount}</span>
                  {deal.base && <CellGloss>{deal.base}</CellGloss>}
                </CellStack>
              ),
            },
          ]}
          rowKey={(deal) => deal.id}
          unit="deals"
        />
      </div>
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the gloss keeps inside the cell its figure sized
    const gloss = await within(canvasElement).findByText("About €9,123,457");
    const cell = gloss.closest("td");
    await waitFor(() =>
      expect(gloss.getBoundingClientRect().right).toBeLessThanOrEqual(
        (cell?.getBoundingClientRect().right ?? 0) + 0.5,
      ),
    );
  },
};

type Counted = {
  id: string;
  name: string;
  contacts: string;
  holders: { name: string; identity: string }[];
};

const counted: Counted[] = [
  {
    id: "c1",
    name: "Zentrum für Robotik Aachen",
    contacts: "12",
    holders: [
      { name: "Rep One", identity: "u1" },
      { name: "Rep Two", identity: "u2" },
      { name: "Lars Weber", identity: "u3" },
      { name: "Ines Roth", identity: "u4" },
      { name: "Tomas Berg", identity: "u5" },
    ],
  },
  { id: "c2", name: "Nordlicht Logistik GmbH", contacts: "3", holders: [] },
];

/**
 * A count with the faces of the people it is about beside it. The figure sets
 * the column's width; the faces are cut at its edge.
 */
export const AsideBesideAFigure: Story = {
  name: "Aside beside a figure",
  render: () => (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "420px" }}>
        <ListTable
          rows={counted}
          columns={[
            {
              key: "name",
              header: "Company",
              fixed: true,
              cell: (company) => company.name,
            },
            {
              key: "contacts",
              header: "Contacts",
              numeric: true,
              cell: (company) => (
                <>
                  <span>{company.contacts}</span>
                  {company.holders.length > 0 && (
                    <CellAside>
                      <AvatarStack contacts={company.holders} max={5} />
                    </CellAside>
                  )}
                </>
              ),
            },
          ]}
          rowKey={(company) => company.id}
          unit="companies"
        />
      </div>
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, an aside wider than the room is cut, not the figure
    const figure = await within(canvasElement).findByText("12");
    const cell = figure.closest("td");
    await waitFor(() => {
      expect(cell?.scrollWidth).toBeGreaterThan(cell?.clientWidth ?? 0);
      expect(figure.getBoundingClientRect().left).toBeGreaterThanOrEqual(
        cell?.getBoundingClientRect().left ?? 0,
      );
    });
    // An ellipsis on the cell would end the line at the figure and drop the aside.
    expect(cell ? getComputedStyle(cell).textOverflow : "").toBe("clip");
  },
};

/**
 * The focused row from the keyboard. J and K or the arrows move the ring, and
 * it runs whole around the row, the frozen name cell included.
 */
export const RowFocus: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <ListTable
        rows={deals}
        columns={columns}
        rowKey={(deal) => deal.id}
        rowHref={(deal) => `#/deals/${deal.id}`}
        onRowClick={() => undefined}
        unit="deals"
      />
    </LocaleProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: keys, J moves the ring and the frozen name cell draws its part
    const canvas = within(canvasElement);
    const first = (await canvas.findByText("Fleet retrofit")).closest("tr");
    first?.focus();
    await userEvent.keyboard("j");
    const second = canvas.getByText("Harbour lighting").closest("tr");
    await expect(second).toHaveFocus();
    const name = second?.querySelector("td");
    await expect(second && getComputedStyle(second).outlineStyle).toBe("solid");
    await expect(name && getComputedStyle(name).outlineStyle).toBe("solid");
  },
};

export const RowFocusDark: Story = { ...RowFocus, globals: { theme: "dark" } };
