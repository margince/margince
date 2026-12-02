// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { Button } from "./atoms";
import { NextBar } from "./nextbar";

afterEach(cleanup);

describe("the Next bar", () => {
  it("says nothing is due rather than drawing an empty move", () => {
    render(<NextBar />);
    expect(
      screen.getByText(englishCopy["standing.next.none"]),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says the caller's own sentence when it gives one", () => {
    render(<NextBar empty="No follow-up task recorded." />);
    expect(screen.getByText("No follow-up task recorded.")).toBeInTheDocument();
    expect(screen.queryByText(englishCopy["standing.next.none"])).toBeNull();
  });

  it("draws the late tag, the reason, Snooze and the other tasks", () => {
    const onSnooze = vi.fn();
    const onOpen = vi.fn();
    render(
      <NextBar
        title="Send the kickoff agenda"
        late={{ label: "41 days late", tone: "danger" }}
        sub="Due 3 Jul · assigned to you"
        snooze={{ onSnooze }}
        more={{ count: 1, onOpen }}
      />,
    );
    expect(screen.getByText("41 days late")).toBeInTheDocument();
    screen.getByRole("button", { name: "Snooze" }).click();
    screen.getByRole("button", { name: "+1 task" }).click();
    expect(onSnooze).toHaveBeenCalledOnce();
    expect(onOpen).toHaveBeenCalledOnce();
  });

  it("counts the other tasks in the link's name", () => {
    render(
      <NextBar
        title="Send the paperwork"
        more={{ count: 2, onOpen: vi.fn() }}
      />,
    );
    expect(screen.getByRole("button", { name: "+2 tasks" })).toBeVisible();
  });

  it("draws no task link when there is no other task", () => {
    render(
      <NextBar title="Reply to Dana" more={{ count: 0, onOpen: vi.fn() }} />,
    );
    expect(screen.queryByRole("button", { name: /task/ })).toBeNull();
  });

  it("names the other tasks when the link is focused", async () => {
    const user = userEvent.setup();
    render(
      <NextBar
        title="Send the quote"
        more={{
          count: 2,
          onOpen: vi.fn(),
          peek: {
            head: "Other open tasks",
            items: [
              { key: "a", title: "Book the site visit", sub: "28 Oct" },
              { key: "b", title: "Update the capacity sheet", sub: "No date" },
            ],
          },
        }}
      />,
    );

    await user.tab();

    const card = screen.getByRole("region", {
      name: englishCopy["co.overview.otherOpen"],
    });
    expect(card).toHaveTextContent("Book the site visit");
    expect(card).toHaveTextContent("Update the capacity sheet");
  });

  it("keeps the set-aside open to a reader whose verb is locked", async () => {
    const user = userEvent.setup();
    const onSnooze = vi.fn();
    render(
      <NextBar
        title="Dana has gone quiet"
        action={<Button reason="Ask Lena for edit access.">Draft email</Button>}
        snooze={{
          onSnooze,
          label: "Hide for me",
          hint: "Hides this card only for you.",
        }}
      />,
    );
    const hide = screen.getByRole("button", { name: "Hide for me" });
    expect(hide).toBeEnabled();
    expect(screen.queryByRole("tooltip")).toBeNull();
    await user.tab();
    expect(hide).toHaveFocus();
    expect(screen.getByRole("tooltip")).toHaveTextContent(
      "Hides this card only for you.",
    );
    await user.click(hide);
    expect(onSnooze).toHaveBeenCalledOnce();
  });
});
