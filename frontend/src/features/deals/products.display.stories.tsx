// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { type ListColumn, ListTable } from "../../design-system/listtable";
import { LocaleProvider } from "../../i18n";
import { ProductPrice, ProductStatus } from "./products.display";

// A product's price and status as the catalogue's columns draw them. Active
// is quiet words, so an inactive or archived product's badge stands out.
const meta: Meta = {
  title: "Settings/Sales/Products and offers/Product price and status",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Product = components["schemas"]["Product"];

const product: Product = {
  id: "p-1",
  name: "Consulting Day",
  unit: "day",
  unit_price_minor: 150000,
  currency: "EUR",
  default_tax_rate: 19,
  billing_model: "one_time",
  active: true,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const catalogue: Product[] = [
  product,
  {
    ...product,
    id: "p-2",
    name: "Annual Licence",
    unit_price_minor: 1200000,
    billing_model: "recurring",
    billing_interval_months: 12,
    active: false,
  },
  {
    ...product,
    id: "p-3",
    name: "Legacy Workshop",
    archived_at: "2026-06-02T08:00:00Z",
  },
];

const columns: ListColumn<Product>[] = [
  { key: "name", header: "Product", fixed: true, cell: (p) => p.name },
  {
    key: "price",
    header: "Price",
    numeric: true,
    cell: (p) => <ProductPrice product={p} />,
  },
  {
    key: "status",
    header: "Status",
    cell: (p) => <ProductStatus product={p} />,
  },
];

function Catalogue() {
  return (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "720px" }}>
        <ListTable<Product>
          rows={catalogue}
          columns={columns}
          rowKey={(p) => p.id}
          unit="products"
        />
      </div>
    </LocaleProvider>
  );
}

// Active, inactive and archived down one column, with a one-time price and a
// yearly one whose period sits under the amount.
export const EachStatus: Story = {
  render: () => <Catalogue />,
};

export const EachStatusDark: Story = {
  render: () => <Catalogue />,
  globals: { theme: "dark" },
};
