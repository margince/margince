/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider, useT } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { openViewStep } from "../testing/listview.testkit";
import { SortStep, sortSummary } from "./listsort";
import type { SortOption } from "./listsurface.dials";
import { ListViewMenu } from "./listviewmenu";

afterEach(cleanup);

const OPTIONS: readonly SortOption[] = [
  { field: "name", label: "Name" },
  { field: "created_at", label: "Created" },
  { field: "amount", label: "Amount", numeric: true },
];

function SortPanel({ initial }: Readonly<{ initial: string }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState(initial);
  const sort = { value, onChange: setValue };
  return (
    <ListViewMenu
      open={open}
      onOpenChange={setOpen}
      filterCount={0}
      changed={false}
      rows={[
        {
          key: "sort",
          label: t("table.sort"),
          value: sortSummary(sort, OPTIONS, t),
          step: () => <SortStep sort={sort} options={OPTIONS} />,
        },
      ]}
    />
  );
}

function draw(initial: string) {
  return render(
    <LocaleProvider initial="en">
      <SortPanel initial={initial} />
    </LocaleProvider>,
  );
}

it("turns the order in force the other way when it is pressed", async () => {
  const user = userEvent.setup();
  draw("-created_at");
  const step = within(await openViewStep(user, "Sort"));
  const created = step.getByRole("radio", { name: "Created descending" });
  expect(created).toBeChecked();

  await user.click(created);

  await waitFor(() =>
    expect(
      step.getByRole("radio", { name: "Created ascending" }),
    ).toBeChecked(),
  );
});

it("holds the server's own order until an attribute is pressed", async () => {
  const user = userEvent.setup();
  draw("");
  const step = within(await openViewStep(user, "Sort"));
  expect(
    step.getByRole("radio", { name: englishCopy["table.sortDefault"] }),
  ).toBeChecked();

  await user.click(step.getByRole("radio", { name: "Amount" }));

  await waitFor(() =>
    expect(
      step.getByRole("radio", { name: "Amount descending" }),
    ).toBeChecked(),
  );
});
