// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import * as stories from "./contactnetwork.stories";

afterEach(cleanup);

const { GraphFailed } = composeStories(stories);

it("shows the server's own sentence in the alert when the graph read fails", async () => {
  render(<GraphFailed />);

  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The contact graph is being rebuilt. Try again in a minute.",
  );
});
