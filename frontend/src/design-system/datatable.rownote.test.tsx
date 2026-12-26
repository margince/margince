/** @vitest-environment happy-dom */

// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { DataTable, type DataTableDetail } from "./datatable";

afterEach(cleanup);

type Stage = Readonly<{ id: string; name: string; refusal?: string }>;
const REFUSAL = "Win odds must be at most 100%.";
const STAGES: readonly Stage[] = [
  { id: "q", name: "Qualified" },
  { id: "d", name: "Discovery", refusal: REFUSAL },
  { id: "p", name: "Proposal" },
];
const CRITERIA = {
  header: "Exit criteria",
  toggleLabel: (stage) => `Show ${stage.name}`,
  render: (stage) => <p>{`Leave ${stage.name}`}</p>,
} satisfies DataTableDetail<Stage>;

function Ladder({
  detail,
  selectedKey,
}: Readonly<{ detail?: DataTableDetail<Stage>; selectedKey?: string }>) {
  const [stages, setStages] = useState(STAGES);
  return (
    <DataTable
      label="Stages"
      columns={[{ key: "name", header: "Name", render: (s) => s.name }]}
      rows={[...stages]}
      rowKey={(stage) => stage.id}
      rowTestId={(stage) => `stage-${stage.id}`}
      rowNote={(stage) => stage.refusal}
      detail={detail}
      selectedKey={selectedKey}
      reorder={{
        header: "Order",
        labels: {
          handle: (stage, position, count) =>
            `Move ${stage.name}, ${position} of ${count}`,
          moved: (stage, position, count) =>
            `${stage.name} is ${position} of ${count}`,
        },
        onReorder: (keys) =>
          setStages(keys.flatMap((key) => STAGES.filter((s) => s.id === key))),
      }}
    />
  );
}

const drawnRows = () =>
  screen
    .getAllByRole("row")
    .map((row) => row.dataset.testid ?? row.textContent);

const noteRow = () => {
  const row = screen.getByText(REFUSAL).closest("tr");
  if (row === null) throw new Error("the note drew no row");
  return row;
};

it("draws a note under its own row alone, and describes that row by it", () => {
  render(<Ladder />);
  expect(drawnRows().slice(1)).toEqual([
    "stage-q",
    "stage-d",
    REFUSAL,
    "stage-p",
  ]);
  expect(screen.getByRole("row", { description: REFUSAL })).toBe(
    screen.getByTestId("stage-d"),
  );
});

it("moves a note with its row and counts rows, not notes", async () => {
  const user = userEvent.setup();
  render(<Ladder />);
  screen.getByRole("button", { name: "Move Discovery, 2 of 3" }).focus();

  await user.keyboard("{ArrowDown}");
  expect(screen.getByRole("button", { name: "Move Discovery, 3 of 3" })).toBe(
    document.activeElement,
  );
  expect(drawnRows().slice(1)).toEqual([
    "stage-q",
    "stage-p",
    "stage-d",
    REFUSAL,
  ]);
  expect(screen.getByRole("row", { description: REFUSAL })).toBe(
    screen.getByTestId("stage-d"),
  );
});

it("lifts a note with the row a pointer carries", () => {
  render(<Ladder />);
  const grip = screen.getByRole("button", { name: "Move Discovery, 2 of 3" });
  fireEvent.pointerDown(grip, { button: 0, pointerId: 1 });
  expect(noteRow().classList.contains("is-lifted")).toBe(true);
  fireEvent.pointerCancel(window, { pointerId: 1 });
  expect(noteRow().classList.contains("is-lifted")).toBe(false);
});

it("joins a noted row to its note, and marks both as selected", () => {
  render(<Ladder selectedKey="d" />);
  const row = screen.getByTestId("stage-d");
  expect(row.classList.contains("datatable-open")).toBe(true);
  expect(row.classList.contains("is-selected")).toBe(true);
  expect(noteRow().classList.contains("is-selected")).toBe(true);
  expect(
    screen.getByTestId("stage-q").classList.contains("datatable-open"),
  ).toBe(false);
});

it("gives a row its hover ground from its note, and from a detail under the note", async () => {
  const user = userEvent.setup();
  render(<Ladder detail={CRITERIA} />);
  await user.click(screen.getByRole("button", { name: "Show Discovery" }));
  const row = screen.getByTestId("stage-d");
  const detail = screen.getByText("Leave Discovery").closest("tr");
  if (detail === null) throw new Error("the detail drew no row");
  expect(noteRow().nextElementSibling).toBe(detail);

  for (const part of [noteRow(), detail]) {
    fireEvent.pointerEnter(part);
    expect(row.hasAttribute("data-detail-hover")).toBe(true);
    fireEvent.pointerLeave(part);
    expect(row.hasAttribute("data-detail-hover")).toBe(false);
  }
});
