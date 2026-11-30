// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { InternalMailHistoryChoice } from "./internalmailhistorychoice";

afterEach(cleanup);

const offer = {
  preview_token: "preview-1",
  received_after: "2026-01-01T00:00:00Z",
  folders: ["Operations"],
};

it.each([
  [false, true],
  [true, false],
])(
  "reports the opposite of a %s box when it is pressed",
  async (checked, reported) => {
    const onChange = vi.fn();
    render(
      <StoryProviders>
        <InternalMailHistoryChoice
          offer={offer}
          checked={checked}
          disabled={false}
          onChange={onChange}
        />
      </StoryProviders>,
    );

    const box = screen.getByRole("checkbox", {
      name: en["internalMail.includeHistory"],
    });
    if (checked) expect(box).toBeChecked();
    else expect(box).not.toBeChecked();

    await userEvent.click(box);

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenCalledWith(reported);
  },
);
