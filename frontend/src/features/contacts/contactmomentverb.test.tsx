// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import * as stories from "./contactmomentverb.stories";

afterEach(cleanup);

const { NotYours, ReadOnlyRole, ReadSeat, RoleRefusesTheAction } =
  composeStories(stories);

it("points the Log verb at the attach refusal on a contact that is not theirs", async () => {
  render(<NotYours />);

  const log = await screen.findByRole("button", {
    name: /Log an interaction/,
  });
  await waitFor(() =>
    expect(log).toHaveAccessibleDescription(en["contact.attachRefused"]),
  );
});

it.each([
  ["a role that only reads", ReadOnlyRole],
  ["a read seat", ReadSeat],
  ["a role short of the action", RoleRefusesTheAction],
])(
  "draws no writing verb for %s, and keeps Open research",
  async (_who, Story) => {
    render(<Story />);

    await screen.findByRole("button", { name: /Open research/ });
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: /Log an interaction/ }),
      ).toBeNull(),
    );
  },
);
