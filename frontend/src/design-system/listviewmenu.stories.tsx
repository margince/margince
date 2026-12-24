// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type ReactNode, useState } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { viewMenuName } from "../testing/listview.names";
import { playOpenView, playOpenViewStep } from "../testing/listview.play";
import { Button, SegmentedControl } from "./atoms";
import { type ListChip, ListSurface } from "./listsurface";
import { ListViewMenu } from "./listviewmenu";

// A list's View button and its panel: a popover from the fold up, a sheet
// below it.

const meta: Meta = {
  title: "Components/Overlays and layering/List view menu",
  component: ListViewMenu,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const CHIPS: readonly ListChip[] = [
  {
    key: "stage",
    label: "Stage",
    allLabel: "Any stage",
    options: [
      { value: "qualified", label: "Qualified" },
      { value: "proposal", label: "Proposal sent" },
    ],
  },
  {
    key: "owner",
    label: "Owner",
    allLabel: "Any owner",
    options: [
      { value: "u1", label: "Lena Brandt" },
      { value: "u2", label: "Otto Fischer" },
    ],
  },
  {
    key: "country",
    label: "Country",
    allLabel: "Any country",
    options: [{ value: "DE", label: "Germany" }],
  },
];

function Surface({
  initialFilters = {},
  initialSort = "-created_at",
  footer = <Button>Save view</Button>,
}: Readonly<{
  initialFilters?: Record<string, string>;
  initialSort?: string;
  footer?: ReactNode;
}>) {
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState(initialSort);
  const [chosen, setChosen] = useState(initialFilters);
  const [archived, setArchived] = useState(false);
  const [layout, setLayout] = useState<"table" | "board">("table");
  const [view, setView] = useState(0);
  const changed = Object.values(chosen).some(Boolean);
  return (
    <ListSurface
      title="Deals"
      views={[{ label: "All" }, { label: "Mine" }]}
      activeView={changed ? -1 : view}
      onViewChange={setView}
      search={{ value: search, onChange: setSearch }}
      sort={{ value: sort, onChange: setSort, initial: "-created_at" }}
      sortOptions={[
        { field: "name", label: "Name" },
        { field: "created_at", label: "Created" },
      ]}
      chips={CHIPS}
      chosen={chosen}
      onChipChange={(key, value) =>
        setChosen((prev) => ({ ...prev, [key]: value }))
      }
      archived={{ checked: archived, onChange: setArchived }}
      changed={changed}
      layout={
        <SegmentedControl
          label="Layout"
          options={["table", "board"]}
          value={layout}
          onChange={setLayout}
          labels={{ table: "Table", board: "Board" }}
        />
      }
      viewRows={[
        {
          key: "pipeline",
          label: "Pipeline",
          value: "Sales",
          step: () => <p className="lt-fvalue-status">Sales</p>,
        },
      ]}
      saveView={footer}
    >
      <p>Rows</p>
    </ListSurface>
  );
}

// Two filters apply and the list has left its view. View counts them and
// carries the dot, and the filters stand in one row under the search.
export const AppliedAndChanged: Story = {
  render: () => (
    <Surface initialFilters={{ stage: "qualified", owner: "u1" }} />
  ),
};

// The search and View stand at one height.
async function expectOneHeight({
  canvasElement,
}: {
  canvasElement: HTMLElement;
}) {
  // browser: layout, the search field and View stand at one height
  const canvas = within(canvasElement);
  const search = await canvas.findByRole("combobox", { name: "Search" });
  const view = await canvas.findByRole("button", { name: /^View/ });
  await waitFor(() => expect(view).toBeVisible());
  const field = search.closest(".lt-search");
  await expect(field?.getBoundingClientRect().height).toBe(
    view.getBoundingClientRect().height,
  );
}

export const OneHeight: Story = {
  render: () => <Surface />,
  play: expectOneHeight,
};

export const PhoneOneHeight: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Surface />,
  play: expectOneHeight,
};

// A dial off its default carries a dot, and its name says "changed".
export const ChangedRows: Story = {
  render: () => <Surface initialFilters={{ owner: "u1" }} initialSort="name" />,
  play: async ({ canvasElement }) => {
    // state: the panel opens only from the View button
    await playOpenView(canvasElement);
  },
};

export const ChangedRowsDark: Story = {
  ...ChangedRows,
  globals: { theme: "dark" },
};

export const PhoneSheetChanged: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Surface initialFilters={{ owner: "u1" }} initialSort="name" />,
  play: async ({ canvasElement }) => {
    // state: the sheet opens only from the View button
    await playOpenView(canvasElement);
  },
};

export const PanelOpen: Story = {
  render: () => <Surface initialFilters={{ stage: "qualified" }} />,
  play: async ({ canvasElement }) => {
    // state: the panel opens only from the View button
    await playOpenView(canvasElement);
  },
};

// German labels too long to share one line: each button keeps its whole
// label, and the second wraps below the first.
export const LongFooterLabels: Story = {
  render: () => (
    <Surface
      footer={
        <>
          <Button>Ansicht speichern</Button>
          <Button>Ansichten verwalten</Button>
        </>
      }
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the second footer button wraps below the first
    const panel = within(await playOpenView(canvasElement));
    const save = panel.getByRole("button", { name: "Ansicht speichern" });
    const manage = panel.getByRole("button", { name: "Ansichten verwalten" });
    await expect(manage.getBoundingClientRect().top).toBeGreaterThan(
      save.getBoundingClientRect().top,
    );
  },
};

export const ArchivedPressed: Story = {
  render: () => <Surface />,
  play: async ({ canvasElement }) => {
    // state: the row presses only once the panel is open
    const panel = await playOpenView(canvasElement);
    const archived = within(panel).getByRole("button", {
      name: englishCopy["list.showArchived"],
    });
    await userEvent.click(archived);
    await waitFor(() =>
      expect(archived).toHaveAttribute("aria-pressed", "true"),
    );
  },
};

export const ArchivedPressedDark: Story = {
  ...ArchivedPressed,
  globals: { theme: "dark" },
};

// A row opens its step in place of the rows, headed by the way back.
export const SortStepOpen: Story = {
  render: () => <Surface />,
  play: async ({ canvasElement }) => {
    // state: a step opens only from its row in the open panel
    await playOpenViewStep(canvasElement, "Sort");
  },
};

export const FiltersStepOpen: Story = {
  render: () => <Surface />,
  play: async ({ canvasElement }) => {
    // state: a step opens only from its row in the open panel
    await playOpenViewStep(canvasElement, "Filters");
  },
};

// An applied filter stands in the Filters step with its value; its own step
// opens on that value and ends with Delete filter.
async function openAppliedOwner({
  canvasElement,
}: {
  canvasElement: HTMLElement;
}) {
  // state: a filter's own step opens only from its row in the Filters step
  const step = within(await playOpenViewStep(canvasElement, "Filters"));
  const owner = await step.findByRole("button", {
    name: "Owner, Lena Brandt, changed",
  });
  await waitFor(() => expect(owner).toBeVisible());
  await userEvent.click(owner);
  const panel = within(
    await screen.findByRole("dialog", { name: viewMenuName() }),
  );
  await panel.findByRole("group", { name: "Owner" });
}

export const AppliedFilterStep: Story = {
  render: () => <Surface initialFilters={{ owner: "u1" }} />,
  play: openAppliedOwner,
};

export const PhoneAppliedFilterStep: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Surface initialFilters={{ owner: "u1" }} />,
  play: openAppliedOwner,
};

// On a phone the panel is a sheet from the bottom, as tall as its rows, headed
// View, with Save view and no Compact.
export const PhoneSheet: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Surface initialFilters={{ stage: "qualified" }} />,
  play: async ({ canvasElement }) => {
    // state: the sheet opens only from the View button
    await playOpenView(canvasElement);
  },
};
