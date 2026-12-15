// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import {
  type RecordFocusCardProps,
  RecordFocusCardProvider,
} from "../../lib/recordfocuscard";
import { taskRow } from "../../testing/home.fixtures";
import { RecordFocusSlot, taskFocusOf } from "./home.detail";

afterEach(cleanup);

describe("the record a task's card is about", () => {
  const task = taskRow("t-1", "Send the signed order form");

  it("is the task's deal before its contact", () => {
    expect(
      taskFocusOf({
        ...task,
        subject: { type: "deal", id: "d-1", label: "Pilot" },
        contact: { id: "c-1" },
      }),
    ).toEqual({ kind: "deal", id: "d-1" });
  });

  it("is the task's contact when no deal is named", () => {
    expect(taskFocusOf({ ...task, contact: { id: "c-1" } })).toEqual({
      kind: "contact",
      id: "c-1",
    });
  });

  it("is the lead a task is filed on, and nothing for a task on no record", () => {
    expect(
      taskFocusOf({
        ...task,
        subject: { type: "lead", id: "l-1", label: "Lan" },
      }),
    ).toEqual({ kind: "lead", id: "l-1" });
    expect(taskFocusOf(task)).toBeUndefined();
  });
});

describe("the record's card in the pane", () => {
  const host = ({ kind, id }: RecordFocusCardProps) => (
    <p>{`card of ${kind} ${id}`}</p>
  );

  it("draws the hosted card for the record", () => {
    render(
      <RecordFocusCardProvider focus={host}>
        <RecordFocusSlot kind="deal" id="d-1" />
      </RecordFocusCardProvider>,
    );
    expect(screen.getByText("card of deal d-1")).toBeVisible();
  });

  it("leaves no empty frame where no shell hosts the card", () => {
    const { container } = render(<RecordFocusSlot kind="deal" id="d-1" />);
    expect(container).toBeEmptyDOMElement();
  });
});
