// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { TOOLBAR_CHIPS } from "../testing/listtoolbarchips";
import { playOpenViewStep } from "../testing/listview.play";
import { ArchivedSwitch, Toolbar } from "./listtoolbar";

// A list's toolbar: the search, one View button, and the applied filters in a
// row under them.

function ToolbarHost({
  initialFilters,
  quickLabels = [],
}: Readonly<{
  initialFilters: Record<string, string>;
  quickLabels?: readonly string[];
}>) {
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState("-created_at");
  const [chosen, setChosen] = useState(initialFilters);
  const [archived, setArchived] = useState(false);
  const [openMenu, setOpenMenu] = useState<string | null>(null);
  return (
    <Toolbar
      search={{ value: search, onChange: setSearch }}
      sort={{ value: sort, onChange: setSort }}
      sortOptions={[
        { field: "name", label: "Name" },
        { field: "created_at", label: "Created" },
      ]}
      chips={TOOLBAR_CHIPS}
      chosen={chosen}
      onChipChange={(key, value) =>
        setChosen((prev) => ({ ...prev, [key]: value }))
      }
      archived={{ checked: archived, onChange: setArchived }}
      viewRows={[]}
      displayRows={[]}
      displayToggles={[]}
      quick={quickLabels.map((label) => ({
        id: label,
        label,
        pressed: false,
        onToggle: () => undefined,
      }))}
      changed={Object.values(chosen).some(Boolean)}
      openMenu={openMenu}
      setOpenMenu={setOpenMenu}
    />
  );
}

function ArchivedAlone({ initial }: Readonly<{ initial: boolean }>) {
  const [checked, setChecked] = useState(initial);
  return (
    <div className="lt-tools">
      <ArchivedSwitch archived={{ checked, onChange: setChecked }} />
    </div>
  );
}

const meta = {
  title: "Components/Text and data display/List toolbar",
  component: ToolbarHost,
  parameters: { layout: "padded" },
  args: { initialFilters: {} },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
} satisfies Meta<typeof ToolbarHost>;
export default meta;

type Story = StoryObj<typeof meta>;

export const SearchAndView: Story = {};

// View counts the applied filters, and each stands as its own row.
export const FiltersApplied: Story = {
  args: { initialFilters: { stage: "qualified", owner: "u1" } },
};

// A value picked in the Filters step stands at once as its row under the search.
export const FiltersStep: Story = {
  play: async ({ canvasElement }) => {
    // state: a row stands only once a value is picked in the Filters step
    const step = within(await playOpenViewStep(canvasElement, "Filters"));
    await userEvent.click(step.getByRole("button", { name: "Stage" }));
    await userEvent.click(
      await screen.findByRole("radio", { name: "Qualified" }),
    );
    await within(canvasElement).findByRole("group", {
      name: "Stage: Qualified",
    });
  },
};

export const FiltersStepDark: Story = {
  ...FiltersStep,
  globals: { theme: "dark" },
};

export const FiltersPhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
  args: { initialFilters: { stage: "qualified", owner: "u1" } },
};

// Quick filters wider than a phone scroll, and the end that hides some fades.
// The keyboard brings the last one clear of that end.
export const QuickFiltersFadePhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
  args: {
    quickLabels: ["Inbound", "Outbound", "Hot", "New", "Dormant", "Unassigned"],
  },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: 320 }}>
        <Story />
      </div>
    ),
  ],
  play: async ({ canvasElement }) => {
    // browser: layout, each pill the keyboard reaches stands clear of the fades
    const canvas = within(canvasElement);
    const names = ["Inbound", "Outbound", "Hot", "New", "Dormant"];
    canvas.getByRole("button", { name: names[0] }).focus();
    for (const name of [...names.slice(1), "Unassigned"]) {
      await userEvent.tab();
      const pill = canvas.getByRole("button", { name });
      await expect(pill).toHaveFocus();
      const strip = pill.parentElement as HTMLElement;
      const box = pill.getBoundingClientRect();
      const row = strip.getBoundingClientRect();
      const fade = (end: string) =>
        strip.classList.contains(`is-clipped-${end}`) ? 32 : 0;
      await waitFor(() => {
        expect(box.left - row.left).toBeGreaterThanOrEqual(fade("start") - 1);
        expect(row.right - box.right).toBeGreaterThanOrEqual(fade("end") - 1);
      });
    }
  },
};

// Alone on a bare list's toolbar it is as wide as its words. It draws no check
// in either state, so a press changes only the On or Off word.
export const ArchivedSwitchAloneOff: Story = {
  render: () => <ArchivedAlone initial={false} />,
};

export const ArchivedSwitchAloneOn: Story = {
  render: () => <ArchivedAlone initial />,
};

export const ArchivedSwitchAloneDark: Story = {
  ...ArchivedSwitchAloneOn,
  globals: { theme: "dark" },
};
