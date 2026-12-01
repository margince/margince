/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StoryProviders } from "../testing/story-utils";
import { RowOpen } from "./rowopen";

afterEach(cleanup);

describe("RowOpen", () => {
  it("opens what the row opens on a press", async () => {
    const onOpen = vi.fn();
    render(
      <StoryProviders>
        <RowOpen label="Open Renewal reminder" onOpen={onOpen} />
      </StoryProviders>,
    );

    await userEvent
      .setup({ delay: null })
      .click(screen.getByRole("button", { name: "Open Renewal reminder" }));

    expect(onOpen).toHaveBeenCalledOnce();
  });

  it("says it opens a dialog when it does", () => {
    render(
      <StoryProviders>
        <RowOpen label="Open Renewal reminder" opensDialog />
      </StoryProviders>,
    );
    expect(
      screen.getByRole("button", { name: "Open Renewal reminder" }),
    ).toHaveAttribute("aria-haspopup", "dialog");
  });

  it("is a link, and no button, for an address", () => {
    render(
      <StoryProviders>
        <RowOpen href="#/tasks/t-1" label="Open Renewal reminder" />
      </StoryProviders>,
    );
    expect(
      screen.getByRole("link", { name: "Open Renewal reminder" }),
    ).toHaveAttribute("href", "/#/tasks/t-1");
    expect(
      screen.queryByRole("button", { name: "Open Renewal reminder" }),
    ).toBeNull();
  });
});
