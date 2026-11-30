// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { currentParams } from "../lib/urlstate";
import { StoryProviders } from "../testing/story-utils";
import { RefusedFiltersNote } from "./refusedfiltersnote";

afterEach(() => {
  cleanup();
  globalThis.history.replaceState(null, "", "#/");
});

it("takes only the refused filters out of the address", async () => {
  globalThis.history.replaceState(
    null,
    "",
    "#/leads?industry=software&country=DE&status=new",
  );
  render(
    <StoryProviders>
      <RefusedFiltersNote
        message="Your role cannot narrow leads by Industry, Country."
        dials={["industry", "country"]}
        names="Industry, Country"
      />
    </StoryProviders>,
  );

  await userEvent.click(
    screen.getByRole("button", { name: "Remove Industry, Country" }),
  );

  expect([...currentParams().keys()]).toEqual(["status"]);
});
