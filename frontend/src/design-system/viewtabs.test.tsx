/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import type { ListView } from "./listsurface.dials";
import { render } from "./listtable.testkit";
import { ViewTabs } from "./viewtabs";

afterEach(cleanup);

const VIEWS: readonly ListView[] = [
  { label: "All", filters: {} },
  { label: "Mine", filters: {} },
  ...["Q1", "Q2", "Q3", "Q4", "Renewals"].map(
    (label): ListView => ({ label, id: label, filters: {}, saved: true }),
  ),
];

function Rail() {
  const [active, setActive] = useState(0);
  return (
    <ViewTabs views={VIEWS} activeView={active} onViewChange={setActive} />
  );
}

const tab = (name: string) => screen.queryByRole("button", { name });

describe("the saved views past the first four", () => {
  it("wait under Views, and the one picked there becomes the lit tab", async () => {
    const user = userEvent.setup();
    render(<Rail />);
    expect(tab("Q4")).toBeInTheDocument();
    expect(tab("Renewals")).toBeNull();

    await user.click(
      screen.getByRole("button", { name: en["list.moreViews"] }),
    );
    await user.click(await screen.findByRole("button", { name: "Renewals" }));

    expect(tab("Renewals")).toHaveAttribute("aria-pressed", "true");
    expect(tab("All")).toHaveAttribute("aria-pressed", "false");
  });
});
