// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import * as stories from "./contactemployers.stories";

afterEach(cleanup);

const { OnlyImportedEpisodes } = composeStories(stories);

it("lists a provider's job history when the contact holds no employment of its own", async () => {
  render(<OnlyImportedEpisodes />);

  expect(await screen.findByText("Bought History Company")).toBeVisible();
  expect(
    screen.queryByText(englishCopy["contact.rail.noEmployment"]),
  ).toBeNull();
  expect(
    await screen.findByRole("button", { name: "Add company" }),
  ).toBeVisible();
});
