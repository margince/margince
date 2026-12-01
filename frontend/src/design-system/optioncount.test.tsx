/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { StoryProviders } from "../testing/story-utils";
import { Button } from "./atoms";
import { OptionCount } from "./optioncount";

afterEach(cleanup);

function drawn(count: Parameters<typeof OptionCount>[0]) {
  render(
    <StoryProviders>
      <Button variant="ghost">
        Contacts
        <OptionCount {...count} />
      </Button>
    </StoryProviders>,
  );
}

describe("OptionCount", () => {
  it("is spoken after the option's name, with its figure in the reader's format", () => {
    drawn({ count: 1240 });
    expect(
      screen.getByRole("button", { name: /^Contacts\s*, 1,240$/ }),
    ).toBeTruthy();
  });

  it("speaks its label in place of the bare figure", () => {
    drawn({ count: 2, label: "2 columns not imported" });
    expect(
      screen.getByRole("button", {
        name: /^Contacts\s*, 2 columns not imported$/,
      }),
    ).toBeTruthy();
  });
});
