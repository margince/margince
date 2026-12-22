// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Hash } from "lucide-react";
import { LocaleProvider } from "../i18n";
import { Badge } from "./atoms";
import type { AvatarKind } from "./avatarfallback";
import { type ListColumn, ListName, ListTable } from "./listtable";

// One record of each kind, as each record list draws its identity cell. The
// chip's outline names the kind, and the marks after a name keep their width.
const meta: Meta = {
  title: "Components/Text and data display/List name",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

type Listed = {
  id: string;
  kind: AvatarKind;
  name: string;
  list: string;
  caption?: string;
  projectKey?: string;
  archived?: boolean;
};

const LISTED: readonly Listed[] = [
  {
    id: "c-1",
    kind: "company",
    name: "Kraftwerk Solutions GmbH",
    list: "Companies",
  },
  {
    id: "p-1",
    kind: "human",
    name: "Anna Weber",
    list: "Contacts",
    caption: "Head of IT",
  },
  { id: "l-1", kind: "lead", name: "Jonas Becker", list: "Leads" },
  // A lead known by nothing yet: the list's words for it, and a chip with no letters.
  { id: "l-2", kind: "lead", name: "", list: "Leads" },
  {
    id: "d-1",
    kind: "deal",
    name: "Fleet retrofit – phase two",
    list: "Deals",
    archived: true,
  },
  {
    id: "pr-1",
    kind: "project",
    name: "Harbour rollout",
    list: "Projects",
    projectKey: "HRB",
  },
  {
    id: "c-2",
    kind: "company",
    name: "Nordlicht Partners AG",
    list: "Partners",
  },
];

const columns: readonly ListColumn<Listed>[] = [
  {
    key: "name",
    header: "Name",
    fixed: true,
    cell: (row) => (
      <ListName
        kind={row.kind}
        identity={row.id}
        name={row.name}
        unnamed="Unnamed lead"
        caption={row.caption}
      >
        {row.projectKey && (
          <Badge job="category" icon={Hash}>
            {row.projectKey}
          </Badge>
        )}
        {row.archived && <Badge job="status">Archived</Badge>}
      </ListName>
    ),
  },
  { key: "list", header: "List", cell: (row) => row.list, phone: "caption" },
];

function Names({ width }: Readonly<{ width?: number }>) {
  return (
    <LocaleProvider initial="en">
      <div style={{ inlineSize: width }}>
        <ListTable<Listed>
          rows={LISTED}
          columns={columns}
          rowKey={(row) => row.id}
          rowHref={(row) => `#/${row.id}`}
          unit="records"
        />
      </div>
    </LocaleProvider>
  );
}

export const EveryKind: Story = { render: () => <Names /> };

// A column narrower than the names: each name is cut short, its marks are not.
export const CutShort: Story = { render: () => <Names width={420} /> };

export const OnAPhone: Story = {
  render: () => <Names />,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
