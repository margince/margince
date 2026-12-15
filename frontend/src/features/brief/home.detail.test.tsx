// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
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
    ).toEqual({ kind: "deal", id: "d-1", label: "Pilot" });
  });

  it("is the task's contact when no deal is named", () => {
    expect(
      taskFocusOf({ ...task, contact: { id: "c-1", label: "Mira Vogel" } }),
    ).toEqual({ kind: "contact", id: "c-1", label: "Mira Vogel" });
  });

  it("is the lead a task is filed on, and nothing for a task on no record", () => {
    expect(
      taskFocusOf({
        ...task,
        subject: { type: "lead", id: "l-1", label: "Lan" },
      }),
    ).toEqual({ kind: "lead", id: "l-1", label: "Lan" });
    expect(taskFocusOf(task)).toBeUndefined();
  });
});

describe("the record's card in the pane", () => {
  const host = ({ kind, id }: RecordFocusCardProps) => (
    <p>{`card of ${kind} ${id}`}</p>
  );

  it("names the record once, as the link to its page, over its hosted card", () => {
    render(
      <RecordFocusCardProvider focus={host}>
        <RecordFocusSlot kind="deal" id="d-1" label="Akeneo · Pilot" />
      </RecordFocusCardProvider>,
    );
    const record = screen.getByRole("region", { name: "Akeneo · Pilot" });
    expect(within(record).getByText("card of deal d-1")).toBeVisible();
    const links = within(record).getAllByRole("link");
    expect(links).toHaveLength(1);
    expect(links[0]?.getAttribute("href")).toContain("d-1");
  });

  it("keeps the link to the record where no shell hosts the card", () => {
    render(<RecordFocusSlot kind="lead" id="l-1" label="" />);
    const link = screen.getByRole("link", {
      name: en["notifications.action.openLead"],
    });
    expect(link.getAttribute("href")).toContain("l-1");
    expect(screen.queryByText(/card of/)).toBeNull();
  });
});
