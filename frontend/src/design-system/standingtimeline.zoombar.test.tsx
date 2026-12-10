// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../i18n";
import { en } from "../i18n/en";
import { ZoomBar } from "./standingtimeline.zoombar";

afterEach(cleanup);

describe("ZoomBar", () => {
  it("says which zoom a refused one matches in an element it points at, not only in its title", () => {
    render(
      <LocaleProvider initial="en">
        <ZoomBar
          zoom="month"
          same={{ quarter: "month" }}
          onZoom={vi.fn()}
          older="done"
        />
      </LocaleProvider>,
    );

    const quarter = screen.getByRole("button", {
      name: en["standing.timeline.zoom.quarter"],
    });
    expect(quarter).toHaveAttribute("aria-disabled", "true");
    const reason = document.getElementById(
      quarter.getAttribute("aria-describedby") ?? "",
    );
    expect(reason).toHaveTextContent(
      translate("en", "standing.timeline.zoom.same", {
        range: en["standing.timeline.zoom.month"],
      }),
    );
    expect(
      screen.getByRole("button", { name: en["standing.timeline.zoom.year"] }),
    ).not.toHaveAttribute("aria-describedby");
  });
});
