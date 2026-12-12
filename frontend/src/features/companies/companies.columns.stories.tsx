// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ListTable } from "../../design-system/listtable";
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

const companies: Company[] = [
  {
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
  },
  {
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
  },
  {
    ...RECORD,
    id: "never",
    display_name: "Internationale Gesellschaft für Präzisionsmaschinen mbH",
    contact_count: 0,
    open_deal_count: 0,
    dormancy: "stale",
  },
];

// The default columns, Owner aside: what the company does, its size, what is
// open there and its signal. A size or industry the record lacks stays empty.
export const Defaults: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <ListTable<Company>
        rows={companies}
        columns={companyColumns({
          t: (key, params) => translate("en", key, params),
          locale: "en",
          recordZone: UTC_ZONE,
          ladderZone: UTC_ZONE,
          extensionTypes: [],
          owner: [],
        })}
        rowKey={(company) => company.id}
        unit="companies"
      />
    </LocaleProvider>
  ),
};
