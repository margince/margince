// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { LocaleProvider } from "../i18n";
import {
  AbsentCell,
  type ListColumn,
  ListTable,
  PendingCell,
  WithheldCell,
} from "./listtable";

// The three marks a list cell draws in place of a value: empty, withheld for
// the reader's role, and still loading.
const meta: Meta = {
  title: "Components/Text and data display/List cell marks",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Contact = {
  id: string;
  name: string;
  company: ReactNode;
  phone: ReactNode;
  deals: ReactNode;
};

const contacts: Contact[] = [
  {
    id: "c1",
    name: "Ines Barros",
    company: "Zentrum für Robotik Aachen",
    phone: "+49 30 12345678",
    deals: "3",
  },
  {
    id: "c2",
    name: "Sam Patel",
    company: <AbsentCell />,
    phone: null,
    deals: "0",
  },
  {
    id: "c3",
    name: "Evelyn Kowalczyk",
    company: <WithheldCell />,
    phone: <WithheldCell />,
    deals: <WithheldCell />,
  },
  {
    id: "c4",
    name: "Hendrik Asmus",
    company: "Nordlicht Logistik GmbH",
    phone: <PendingCell />,
    deals: <PendingCell />,
  },
];

const columns: ListColumn<Contact>[] = [
  { key: "name", header: "Name", fixed: true, cell: (row) => row.name },
  {
    key: "company",
    header: "Company",
    holds: "company",
    cell: (row) => row.company,
  },
  { key: "phone", header: "Phone", holds: "phone", cell: (row) => row.phone },
  { key: "deals", header: "Deals", numeric: true, cell: (row) => row.deals },
];

function Marks() {
  return (
    <LocaleProvider initial="en">
      <div style={{ maxWidth: "820px" }}>
        <ListTable
          rows={contacts}
          columns={columns}
          rowKey={(row) => row.id}
          onRowClick={() => undefined}
          unit="contacts"
        />
      </div>
    </LocaleProvider>
  );
}

/** A value, an empty one (the dash), a withheld one (the crossed eye) and one still loading. */
export const EmptyWithheldAndPending: Story = {
  name: "Empty, withheld and pending",
  render: () => <Marks />,
};

export const EmptyWithheldAndPendingDark: Story = {
  ...EmptyWithheldAndPending,
  name: "Empty, withheld and pending, dark",
  globals: { theme: "dark" },
};

/** On a phone the rows fold into cards, and a mark takes no line in them. */
export const EmptyWithheldAndPendingOnAPhone: Story = {
  ...EmptyWithheldAndPending,
  name: "Empty, withheld and pending, on a phone",
  globals: { viewport: { value: "phone" } },
};
