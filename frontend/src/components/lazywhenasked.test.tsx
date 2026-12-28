// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StoryProviders } from "../testing/story-utils";
import { lazyBehindPage } from "./lazywhenasked";

type PanelProps = Readonly<{ open: boolean }>;
const code = {
  default: ({ open }: PanelProps) => (open ? <p>The panel</p> : null),
};
const isOpen = (props: PanelProps) => props.open;

afterEach(cleanup);

describe("a panel whose code loads behind its page", () => {
  function page(load: () => Promise<typeof code>) {
    const Panel = lazyBehindPage<PanelProps>(load, isOpen);
    const draw = (open: boolean) => (
      <StoryProviders>
        <h1>The page</h1>
        <Panel open={open} />
      </StoryProviders>
    );
    const { rerender } = render(draw(false));
    return { open: () => rerender(draw(true)) };
  }

  it("is on screen in the same step as its open", async () => {
    const panel = page(async () => code);
    await act(async () => {});
    expect(screen.queryByText("The panel")).toBeNull();
    panel.open();
    expect(screen.getByText("The panel")).toBeTruthy();
  });

  it("leaves the page alone when the closed code fails, and asks again on the open", async () => {
    const load = vi
      .fn(async () => code)
      .mockRejectedValueOnce(new Error("offline"));
    const panel = page(load);
    await act(async () => {});
    expect(load).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("heading", { name: "The page" })).toBeTruthy();
    panel.open();
    expect(await screen.findByText("The panel")).toBeTruthy();
  });
});
