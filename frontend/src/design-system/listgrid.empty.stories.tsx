// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { LocaleProvider } from "../i18n";
import { type ListColumn, ListTable } from "./listtable";

// The line a list with no rows draws, by what narrows it. The sentences of
// none yet, a verb, chosen filters, a search and a note are in `List table`.
const meta: Meta = {
  title: "Components/Text and data display/List empty line",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Company = Readonly<{ id: string; name: string; contacts: number }>;

const columns: ListColumn<Company>[] = [
  { key: "name", header: "Company", fixed: true, cell: (row) => row.name },
  {
    key: "contacts",
    header: "Contacts",
    numeric: true,
    cell: (row) => row.contacts,
  },
];

type Narrowing = Readonly<{
  countScope?: string;
  scopeKey?: string;
  initialSearch?: string;
  emptyLine?: string;
}>;

function NoCompanies({ initialSearch, ...narrowing }: Narrowing) {
  const [search, setSearch] = useState(initialSearch ?? "");
  return (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "720px" }}>
        <ListTable<Company>
          rows={[]}
          columns={columns}
          rowKey={(row) => row.id}
          unit="companies"
          search={{ value: search, answered: search, onChange: setSearch }}
          {...narrowing}
        />
      </div>
    </LocaleProvider>
  );
}

// The count line names a scope, so none yet says where: "No companies in
// Sales yet."
export const NoneInAScope: Story = {
  render: () => <NoCompanies countScope="Sales" />,
};

// A tab narrows the list and no count names it: the filters sentence, with no
// Clear, since no button here undoes a tab.
export const NarrowedByAScope: Story = {
  render: () => <NoCompanies scopeKey="mine" />,
};

// A search alone, in the dark theme: the quoted words and Clear search.
export const SearchedDark: Story = {
  render: () => <NoCompanies initialSearch="zzqxv" />,
  globals: { theme: "dark" },
};

// A view that names its own emptiness replaces the sentence and its Clear.
export const TheCallersOwnLine: Story = {
  render: () => (
    <NoCompanies emptyLine="No company has a contract ending this quarter." />
  ),
};
