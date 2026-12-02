/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { PanelNotices } from "./panelnotices";

afterEach(cleanup);

const REFUSED = { title: "Not saved", error: new Error("network down") };

function drawn(props: Parameters<typeof PanelNotices>[0]) {
  return render(
    <LocaleProvider initial="en">
      <PanelNotices {...props} />
    </LocaleProvider>,
  );
}

describe("PanelNotices", () => {
  it("draws nothing when there is nothing to say", () => {
    const { container } = drawn({});
    expect(container.querySelector(".panel-notices")).toBeNull();
  });

  it("says the read-only posture once", () => {
    drawn({ readOnly: "You can view this list but not change it." });
    expect(
      screen.getByText("You can view this list but not change it."),
    ).toBeVisible();
    expect(screen.queryByText("Not saved")).toBeNull();
  });

  it("says the refused write by its title", () => {
    drawn({ refused: REFUSED });
    expect(screen.getByText("Not saved")).toBeVisible();
  });

  it("interrupts with the refusal, under the id the refused control names", () => {
    drawn({ refused: { ...REFUSED, id: "refusal" } });
    const alert = screen.getByRole("alert");
    expect(alert.id).toBe("refusal");
    expect(alert).toHaveTextContent("Not saved");
  });

  it("says both when the reader may not write and a write was refused", () => {
    drawn({
      readOnly: "You can view this list but not change it.",
      refused: REFUSED,
    });
    expect(screen.getByText("Not saved")).toBeVisible();
    expect(
      screen.getByText("You can view this list but not change it."),
    ).toBeVisible();
  });
});
