/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import type { CreateField } from "./create.fields";
import { FlowFieldRow, ReadOnlyFieldRow } from "./edit.rows";

afterEach(cleanup);

const OWNER: CreateField = { key: "owner", labelText: "Owner" };

it("reads a locked field with its value and the reason it is locked", () => {
  render(
    <LocaleProvider initial="en">
      <ReadOnlyFieldRow
        field={{ key: "expected_arr", label: "deal.expectedArr" }}
        readOnly={{ reading: "€48,000.00", reason: "Set by the signed offer" }}
      />
    </LocaleProvider>,
  );
  const group = screen.getByRole("group", {
    name: englishCopy["deal.expectedArr"],
  });
  expect(group).toHaveTextContent("€48,000.00");
  expect(group).toHaveAccessibleDescription("Set by the signed offer");
});

it("offers the verb of the flow that changes a field, and follows it once", async () => {
  const onFollow = vi.fn();
  const open = vi.fn();
  render(
    <LocaleProvider initial="en">
      <FlowFieldRow
        field={OWNER}
        flow={{ open, reading: "Ana Brandt" }}
        disabled={false}
        onFollow={onFollow}
      />
    </LocaleProvider>,
  );
  expect(screen.getByText("Ana Brandt")).toBeVisible();
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: "Change Owner" }));
  expect(onFollow).toHaveBeenCalledExactlyOnceWith(open);
});
