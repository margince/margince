/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { MomentEvidence } from "./momentevidence";

type Evidence = components["schemas"]["ContactMomentEvidence"];

const mail: Evidence = {
  type: "activity",
  id: "a-1",
  label: "Re: Pilot slots",
  snippet: "Two slots next week would work.",
};
const task: Evidence = { type: "task", id: "t-1", label: "Send the offer" };

function show(props: Parameters<typeof MomentEvidence>[0]) {
  return render(
    <LocaleProvider initial="en">
      <MomentEvidence {...props} />
    </LocaleProvider>,
  );
}

const listed = () =>
  screen.getAllByRole("listitem").map((li) => li.textContent);

const glyphs = () =>
  screen
    .getAllByRole("listitem")
    .map((li) => li.querySelector("svg")?.innerHTML);

describe("the sources under a moment's reason", () => {
  it("lists each source by name, with its quote where one was sent", () => {
    show({ evidence: [mail, task] });

    expect(listed()).toEqual([
      "Re: Pilot slotsTwo slots next week would work.",
      "Send the offer",
    ]);
  });

  it("names a record cited twice only once", () => {
    show({ evidence: [mail, task, mail] });

    expect(screen.getAllByText("Re: Pilot slots")).toHaveLength(1);
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("keeps two derived facts apart by their names", () => {
    show({
      evidence: [
        { type: "relationship_change", label: "Contact went quiet" },
        { type: "relationship_change", label: "A new buyer appeared" },
      ],
    });

    expect(listed()).toEqual(["Contact went quiet", "A new buyer appeared"]);
  });

  it("opens the source the reader presses", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    show({ evidence: [mail, task], onOpen });

    await user.click(screen.getByRole("button", { name: "Send the offer" }));

    expect(onOpen).toHaveBeenCalledExactlyOnceWith(task);
  });

  it("draws a derived fact as text, because there is no record to open", () => {
    show({
      evidence: [{ type: "relationship_change", label: "Contact went quiet" }],
      onOpen: vi.fn(),
    });

    expect(screen.getByText("Contact went quiet")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("draws every source as text where the page cannot open one", () => {
    show({ evidence: [mail, task] });

    expect(screen.getByText("Send the offer")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("draws the icon of the kind the page names over the source's own type", () => {
    show({
      evidence: [task, mail, { type: "activity", id: "a-2", label: "Call" }],
      kindOf: (item) => (item.id === "a-1" ? "task" : item.type),
    });
    const [ownTask, renamed, plain] = glyphs();

    expect(ownTask).toBeTruthy();
    expect(renamed).toBe(ownTask);
    expect(plain).toBeTruthy();
    expect(plain).not.toBe(ownTask);
  });
});
