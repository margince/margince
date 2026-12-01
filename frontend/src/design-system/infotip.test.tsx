/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { InfoTip } from "./infotip";

afterEach(cleanup);

const REASON = "Margince lowered this from the 50% that the stage gives.";

it("raises its reason when the mark takes keyboard focus", async () => {
  render(<InfoTip label="Why this probability" text={REASON} />);
  const mark = screen.getByRole("button", { name: "Why this probability" });
  expect(screen.queryByRole("tooltip")).toBeNull();

  await userEvent.tab();

  expect(mark).toHaveFocus();
  expect(screen.getByRole("tooltip")).toHaveTextContent(REASON);
});
