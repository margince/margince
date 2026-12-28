// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  type SelectAll,
  SelectAllControls,
  useRowSelection,
} from "./listselection";
import { ListTable } from "./listtable";
import { PickVerb, SelectionBar, SelectionCount } from "./selectionbar";

// A list's bulk bar: the count, the owner verb, and at its end Select all and
// Clear selection. While Select all reads the pages it does not hold yet, the
// bar says how far it got.
const meta: Meta<typeof SelectAllControls> = {
  title: "Components/Text and data display/List selection",
  component: SelectAllControls,
  parameters: { layout: "padded" },
  decorators: [
    (Story, { parameters }) => (
      <LocaleProvider initial="en">
        {parameters.ownBar ? (
          <Story />
        ) : (
          <SelectionBar>
            <SelectionCount count={1} />
            <Story />
          </SelectionBar>
        )}
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof SelectAllControls>;

const resting: SelectAll = {
  page: { shown: true, checked: false, mixed: true, toggle: () => undefined },
  complete: false,
  atLimit: false,
  capped: false,
  pending: false,
  progress: undefined,
  run: () => undefined,
  clear: () => undefined,
  limit: 500,
};

export const Resting: Story = { args: { all: resting } };

// Select all is reading: the bar says how many rows it holds of the limit.
export const Reading: Story = {
  args: {
    all: { ...resting, pending: true, progress: { held: 150, of: 500 } },
  },
};

// The server sent no count, so the bar counts the rows without a target.
export const ReadingUncounted: Story = {
  args: {
    all: {
      ...resting,
      pending: true,
      progress: { held: 150, of: undefined },
    },
  },
};

// The limit is reached and more rows match: the bar says why it stopped.
export const AtTheLimit: Story = {
  args: { all: { ...resting, atLimit: true, capped: true } },
};

// The owner verb a picker arms: outlined and refused while nothing is picked,
// so a resting bar puts no second fill beside the head's verb.
function OwnerVerb({ owner }: Readonly<{ owner: string }>) {
  return (
    <PickVerb
      pick={{
        "aria-label": "New owner",
        placeholder: "Choose owner",
        value: owner,
        options: [
          { value: "u-1", label: "Lena Fischer" },
          { value: "u-2", label: "Mia Berg" },
        ],
        onChange: () => undefined,
      }}
      verb="Assign owner"
      onPress={() => undefined}
    />
  );
}

export const OwnerNotPicked: Story = { render: () => <OwnerVerb owner="" /> };

// An owner picked: the verb is the bar's one fill.
export const OwnerPicked: Story = { render: () => <OwnerVerb owner="u-1" /> };

const CONTACTS = ["Lena Fischer", "Mia Berg", "Omar Haddad"].map((name) => ({
  id: name,
  name,
}));
type Contact = (typeof CONTACTS)[number];

function ContactsTable() {
  const picked = useRowSelection({ rows: CONTACTS, keyOf: (row) => row.id });
  return (
    <ListTable<Contact>
      rows={CONTACTS}
      columns={[
        { key: "name", header: "Name", cell: (row) => row.name, fixed: true },
      ]}
      rowKey={(row) => row.id}
      unit="contacts"
      selection={{
        selected: picked.selected,
        onChange: picked.onChange,
        label: (row) => `Select ${row.name}`,
        bar: <SelectionCount count={picked.selected.size} />,
      }}
    />
  );
}

// Every row ticked by keyboard: Select all has left, and the bar it stood in
// takes the focus with the house ring.
export const AllSelectedByKeyboard: Story = {
  args: { all: resting },
  parameters: { ownBar: true },
  render: () => <ContactsTable />,
  play: async ({ canvasElement }) => {
    // browser: keys, Enter on Select all leaves the ring on the bar
    const canvas = within(canvasElement);
    canvas.getByRole("checkbox", { name: "Select Lena Fischer" }).focus();
    await userEvent.keyboard(" ");
    const all = await canvas.findByRole("button", {
      name: englishCopy["bulk.selectAll"],
    });
    all.focus();
    await userEvent.keyboard("{Enter}");
    const count = await canvas.findByText(
      englishCopy["bulk.selected_other"].replace("{count}", "3"),
    );
    const bar = count.closest(".lt-bulkbar");
    await expect(bar).toHaveFocus();
    await expect(bar).toHaveStyle({ outlineStyle: "solid" });
  },
};

export const AllSelectedByKeyboardDark: Story = {
  ...AllSelectedByKeyboard,
  globals: { theme: "dark" },
};
