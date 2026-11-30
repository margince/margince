/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { TOOLBAR_CHIPS } from "../testing/listtoolbarchips";
import { openViewStep } from "../testing/listview.testkit";
import { Toolbar } from "./listtoolbar";

afterEach(cleanup);

function Host() {
  const [chosen, setChosen] = useState<Record<string, string>>({});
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
        chips={TOOLBAR_CHIPS}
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

it("stands a value picked in the Filters step as a row under the search", async () => {
  const user = userEvent.setup();
  render(<Host />);
  expect(screen.queryByRole("group", { name: "Stage: Qualified" })).toBeNull();

  const step = await openViewStep(user, "Filters");
  await user.click(within(step).getByRole("button", { name: "Stage" }));
  await user.click(await screen.findByRole("radio", { name: "Qualified" }));

  expect(
    await screen.findByRole("group", { name: "Stage: Qualified" }),
  ).toBeVisible();
});
