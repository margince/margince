/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { ChipValueList } from "./listfiltervalues";
import type { ListChip } from "./listsurface";

afterEach(cleanup);

it("hands a chip's own editor the value applied now", () => {
  const minimum: ListChip = {
    key: "seats",
    label: "Seats",
    allLabel: "Any number of seats",
    options: [],
    editor: (value) => <input aria-label="At least" defaultValue={value} />,
    appliedName: undefined,
  };
  render(
    <LocaleProvider initial="en">
      <ChipValueList chip={minimum} value="25" onPick={vi.fn()} />
    </LocaleProvider>,
  );

  expect(screen.getByRole("textbox", { name: "At least" })).toHaveValue("25");
});
