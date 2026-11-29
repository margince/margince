// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import * as stories from "./contacttabs.stories";

afterEach(cleanup);

const { ReadShareOffersNoReply } = composeStories(stories);

it("offers no Reply on a contact the reader may only read", async () => {
  render(<ReadShareOffersNoReply />);

  await screen.findByRole("button", { name: "Threads" });
  expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
});
