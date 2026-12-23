/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { MomentPicker } from "./scheduledmoment";

afterEach(cleanup);

function renderPicker(waiting?: boolean) {
  const onPick = vi.fn();
  const onOther = vi.fn();
  render(
    <LocaleProvider initial="en">
      <MomentPicker
        now={new Date("2026-08-31T10:00:00Z")}
        zone={browserZone()}
        onPick={onPick}
        waiting={waiting}
      >
        <button type="button" onClick={onOther}>
          Other
        </button>
      </MomentPicker>
    </LocaleProvider>,
  );
  const preset = screen.getByRole("button", {
    name: new RegExp(en["compose.scheduleTomorrow"]),
  });
  return { onPick, onOther, preset };
}

it("refuses every preset while it waits, and leaves the caller's own controls alone", async () => {
  const user = userEvent.setup();
  const { onPick, onOther } = renderPicker(true);
  const other = screen.getByRole("button", { name: "Other" });
  const presets = screen
    .getAllByRole("button")
    .filter((button) => button !== other);
  expect(presets).toHaveLength(3);
  for (const preset of presets) {
    await user.click(preset);
    expect(preset).toHaveFocus();
    expect(preset).toHaveAttribute("aria-disabled", "true");
    expect(preset).not.toHaveAttribute("aria-busy");
  }
  expect(onPick).not.toHaveBeenCalled();

  await user.click(other);
  expect(onOther).toHaveBeenCalledOnce();
});

it("hands over a preset's wall clock when nothing holds it", async () => {
  const { onPick, preset } = renderPicker();
  expect(preset).not.toHaveAttribute("aria-disabled");
  await userEvent.setup().click(preset);
  expect(onPick).toHaveBeenCalledExactlyOnceWith("2026-09-01T08:00");
});
