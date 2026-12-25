// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { rowMenuName } from "../../testing/worklist.testkit";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

afterEach(cleanup);

const aboutRecord = row({
  id: "task-1",
  title: "Review the contract",
  subject: { type: "contact", id: "c-1", label: "Example Contact" },
});

it("goes by the record, with the task's own words beside it", () => {
  renderWithQueryClient(<WorklistRow item={aboutRecord} owner="" />);
  expect(screen.getByRole("button", { name: "Example Contact" })).toBeTruthy();
  expect(screen.getByText("Review the contract")).toBeTruthy();
});

it("names its menu by the task, which tells two rows of one record apart", () => {
  renderWithQueryClient(<WorklistRow item={aboutRecord} owner="" />);
  expect(
    screen.getByRole("button", { name: rowMenuName("Review the contract") }),
  ).toBeTruthy();
});

it("goes by its own words where it has no record, and says them once", () => {
  renderWithQueryClient(
    <WorklistRow item={row({ title: "Update the forecast" })} owner="" />,
  );
  expect(screen.getAllByText("Update the forecast")).toHaveLength(1);
});

it("keeps a short title that the record's name happens to hold", () => {
  renderWithQueryClient(
    <WorklistRow
      item={row({
        title: "Call",
        subject: { type: "contact", id: "c-1", label: "Mia Callahan" },
      })}
      owner=""
    />,
  );
  expect(screen.getByText("Call")).toBeTruthy();
});

it("says when what it is about cannot be opened", () => {
  renderWithQueryClient(
    <WorklistRow
      item={row({
        source: "conversation_claim",
        title: "Send revised pricing",
        subject: undefined,
        actions: ["open"],
      })}
      owner=""
    />,
  );
  expect(
    screen.getByText(new RegExp(en["worklist.sourceUnavailable"])),
  ).toBeTruthy();
});
