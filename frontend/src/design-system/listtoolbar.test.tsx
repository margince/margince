/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { openViewStep } from "../testing/listview.testkit";
import type { ListChip } from "./listsurface.dials";
import { Toolbar } from "./listtoolbar";

afterEach(cleanup);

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
    options: [{ value: "u1", label: "Lena Brandt" }],
  },
];

function Host({
  initialFilters,
}: Readonly<{ initialFilters: Record<string, string> }>) {
  const [chosen, setChosen] = useState(initialFilters);
  const [openMenu, setOpenMenu] = useState<string | null>(null);
  return (
    <LocaleProvider initial="en">
      <Toolbar
        search={{ value: "", onChange: () => undefined }}
        sort={{ value: "-created_at", onChange: () => undefined }}
        sortOptions={[
          { field: "name", label: "Name" },
          { field: "created_at", label: "Created" },
        ]}
        chips={CHIPS}
        chosen={chosen}
        onChipChange={(key, value) =>
          setChosen((prev) => ({ ...prev, [key]: value }))
        }
        archived={{ checked: false, onChange: () => undefined }}
        viewRows={[]}
        displayRows={[]}
        displayToggles={[]}
        changed={Object.values(chosen).some(Boolean)}
        openMenu={openMenu}
        setOpenMenu={setOpenMenu}
      />
    </LocaleProvider>
  );
}

it("offers the search and one View button", () => {
  render(<Host initialFilters={{}} />);
  expect(screen.getByRole("combobox", { name: "Search" })).toBeVisible();
  expect(screen.getByRole("button", { name: "View" })).toBeVisible();
});

it("counts the applied filters on View and stands each as its own row", () => {
  render(<Host initialFilters={{ stage: "qualified", owner: "u1" }} />);
  expect(
    screen.getByRole("button", { name: "View, 2 filters, changed" }),
  ).toBeVisible();
  expect(screen.getByRole("group", { name: "Stage: Qualified" })).toBeVisible();
  expect(
    screen.getByRole("group", { name: "Owner: Lena Brandt" }),
  ).toBeVisible();
});

it("stands a value picked in the Filters step as a row under the search", async () => {
  const user = userEvent.setup();
  render(<Host initialFilters={{}} />);
  expect(screen.queryByRole("group", { name: "Stage: Qualified" })).toBeNull();

  const step = await openViewStep(user, "Filters");
  await user.click(within(step).getByRole("button", { name: "Stage" }));
  await user.click(await screen.findByRole("radio", { name: "Qualified" }));

  expect(
    await screen.findByRole("group", { name: "Stage: Qualified" }),
  ).toBeVisible();
});
