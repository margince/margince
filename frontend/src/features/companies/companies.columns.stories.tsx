// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { ListTable } from "../../design-system/listtable";
import {
  ASIDE_FLOOR_CAP,
  CELL_ASIDE_CLASS,
} from "../../design-system/listtable.floors";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider, translate } from "../../i18n";
import type { Company } from "./companies";
import { companyColumns } from "./companies.columns";

const meta: Meta = {
  title: "Records/Company list columns",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const DAY_MS = 86_400_000;
const touchedDaysAgo = (days: number) =>
  new Date(Date.now() - days * DAY_MS).toISOString();

const RECORD = {
  source: "manual",
  captured_by: "human:demo",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
} as const;

const touched: Company = {
  ...RECORD,
  id: "touched",
  display_name: "Nordlicht Maschinenbau GmbH",
  industry: "manufacturing",
  size_band: "51-200",
  contact_count: 7,
  open_deal_count: 2,
  last_activity_at: touchedDaysAgo(2),
  last_activity_precision: "instant",
  dormancy: "active",
};
const quiet: Company = {
  ...RECORD,
  id: "quiet",
  display_name: "Fernweh Logistics AG",
  address: { city: "Leipzig" },
  size_band: "11-50",
  contact_count: 3,
  open_deal_count: 0,
  last_activity_at: touchedDaysAgo(64),
  last_activity_precision: "instant",
  dormancy: "dormant",
};
const never: Company = {
  ...RECORD,
  id: "never",
  display_name: "Internationale Gesellschaft für Präzisionsmaschinen mbH",
  contact_count: 0,
  open_deal_count: 0,
  dormancy: "stale",
};
const companies: Company[] = [touched, quiet, never];

const columns = companyColumns({
  t: (key, params) => translate("en", key, params),
  locale: "en",
  recordZone: UTC_ZONE,
  ladderZone: UTC_ZONE,
  extensionTypes: [],
  owner: [],
});

function CompanyTable({ rows }: Readonly<{ rows: Company[] }>) {
  return (
    <LocaleProvider initial="en">
      <ListTable<Company>
        rows={rows}
        columns={columns}
        rowKey={(company) => company.id}
        unit="companies"
      />
    </LocaleProvider>
  );
}

// The default columns, Owner aside: what the company does, its size, what is
// open there and its signal. A size or industry the record lacks stays empty.
export const Defaults: Story = {
  render: () => <CompanyTable rows={companies} />,
};

const holder = (user_id: string, display_name: string) => ({
  user_id,
  display_name,
});

const withHolders: Company[] = [
  {
    ...touched,
    id: "one-holder",
    hidden_contact_holders: [holder("u-1", "Dana Kroll")],
  },
  {
    ...quiet,
    id: "four-holders",
    hidden_contact_holders: [
      holder("u-1", "Dana Kroll"),
      holder("u-2", "Minh Tran"),
      holder("u-3", "Rosie Abel"),
      holder("u-4", "Max Ude"),
    ],
  },
  {
    ...never,
    id: "none-visible",
    display_name: "Kranich Medical Devices AG",
    hidden_contact_holders: [holder("u-2", "Minh Tran")],
  },
];

// Colleagues hold contacts the reader cannot see: their faces (three, then
// +N) before the count. The sentence naming them opens on a press.
export const HiddenContactHolders: Story = {
  render: () => <CompanyTable rows={withHolders} />,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, Escape closes the sentence and focus returns
    const canvas = within(canvasElement);
    const press = await canvas.findByRole("button", {
      name: "4 members have contacts here you cannot see",
    });
    await userEvent.click(press);
    const body = within(canvasElement.ownerDocument.body);
    await body.findByText(/Ask for an introduction\./);
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(press).toHaveFocus());
  },
};

const manyHolders: Company[] = [
  {
    ...touched,
    id: "many-holders",
    contact_count: 1234,
    hidden_contact_holders: Array.from({ length: 102 }, (_, index) =>
      holder(`u-${index}`, `Member ${index + 1}`),
    ),
  },
];

// The room the aside asks of the column's floor: its whole width, cut or not,
// and the gap before it. Its padding is left out, as its margin gives it back.
function asideOf(canvasElement: HTMLElement) {
  const aside = canvasElement.querySelector(`.${CELL_ASIDE_CLASS}`);
  const line = aside?.parentElement;
  if (!(aside instanceof HTMLElement) || !line) {
    throw new Error("the count draws no aside");
  }
  const style = getComputedStyle(aside);
  const reach =
    aside.scrollWidth -
    Number.parseFloat(style.paddingLeft) -
    Number.parseFloat(style.paddingRight) +
    Number.parseFloat(getComputedStyle(line).columnGap);
  return { aside, reach };
}

// The widest aside a count takes: the eye, three faces and "+99", which the
// column's floor makes room for whole. A 20px face is all monogram, so none
// overlaps the next.
export const HoldersAtTheirWidest: Story = {
  render: () => <CompanyTable rows={manyHolders} />,
  play: async ({ canvasElement }) => {
    // browser: layout, the eye, three faces apart and "+99" fit inside ASIDE_FLOOR_CAP
    const canvas = within(canvasElement);
    await canvas.findByText("+99");
    const { aside, reach } = asideOf(canvasElement);
    await expect(reach).toBeLessThanOrEqual(ASIDE_FLOOR_CAP);
    const faces = [...aside.querySelectorAll(".avatar-stack-item")].map(
      (face) => face.getBoundingClientRect(),
    );
    await expect(faces).toHaveLength(3);
    for (const [index, face] of faces.slice(1).entries()) {
      await expect(face.left).toBeGreaterThan(faces[index]?.right ?? Infinity);
    }
  },
};

const crowdedHolders: Company[] = [
  {
    ...touched,
    id: "crowded-holders",
    contact_count: 1234,
    hidden_contact_holders: Array.from({ length: 1234 }, (_, index) =>
      holder(`u-${index}`, `Member ${index + 1}`),
    ),
  },
];

// Past 99 more holders the faces end in "99+", so the aside is no wider than
// at "+99" and its focus ring stays inside the cut.
export const HoldersPastNinetyNine: Story = {
  render: () => <CompanyTable rows={crowdedHolders} />,
  play: async ({ canvasElement }) => {
    // browser: layout, "99+" keeps the aside inside ASIDE_FLOOR_CAP and its focus ring whole
    const canvas = within(canvasElement);
    await canvas.findByText("99+");
    const { aside, reach } = asideOf(canvasElement);
    await expect(reach).toBeLessThanOrEqual(ASIDE_FLOOR_CAP);
    const press = within(aside).getByRole("button", {
      name: "1,234 members have contacts here you cannot see",
    });
    press.focus();
    const ring = getComputedStyle(press);
    await expect(ring.outlineStyle).not.toBe("none");
    const spread =
      Number.parseFloat(ring.outlineOffset) +
      Number.parseFloat(ring.outlineWidth);
    const drawn = press.getBoundingClientRect();
    const cut = aside.getBoundingClientRect();
    await expect(drawn.left - spread).toBeGreaterThanOrEqual(cut.left);
    await expect(drawn.top - spread).toBeGreaterThanOrEqual(cut.top);
    await expect(drawn.right + spread).toBeLessThanOrEqual(cut.right);
    await expect(drawn.bottom + spread).toBeLessThanOrEqual(cut.bottom);
  },
};

// A role that may not read contacts or computed figures: both counts carry
// the withheld mark, never a 0 and never the dash.
export const CountsWithheld: Story = {
  render: () => (
    <CompanyTable
      rows={companies.map(
        ({ contact_count, open_deal_count, ...company }) => company,
      )}
    />
  ),
};
