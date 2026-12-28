/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { DealStatusBadge } from "./dealstatusbadge";

afterEach(cleanup);

describe("the deal status badge", () => {
  it("names each status in the reader's language", () => {
    render(
      <LocaleProvider initial="vi">
        <DealStatusBadge status="open" />
        <DealStatusBadge status="won" />
        <DealStatusBadge status="lost" />
      </LocaleProvider>,
    );
    expect(screen.getByText("Đang mở")).toBeTruthy();
    expect(screen.getByText("Thắng")).toBeTruthy();
    expect(screen.getByText("Thất bại")).toBeTruthy();
    expect(screen.queryByText("open")).toBeNull();
  });

  it("names the three statuses in English", () => {
    render(
      <LocaleProvider initial="en">
        <DealStatusBadge status="open" />
        <DealStatusBadge status="won" />
        <DealStatusBadge status="lost" />
      </LocaleProvider>,
    );
    expect(screen.getByText("Open")).toBeTruthy();
    expect(screen.getByText("Won")).toBeTruthy();
    expect(screen.getByText("Lost")).toBeTruthy();
  });

  it("draws won in green and a lost or open deal as a grey result", () => {
    render(
      <LocaleProvider initial="en">
        <DealStatusBadge status="open" />
        <DealStatusBadge status="won" />
        <DealStatusBadge status="lost" />
      </LocaleProvider>,
    );
    const toneOf = (label: string) =>
      screen.getByText(label).closest(".badge")?.className;
    expect(toneOf("Won")).toBe("badge badge-success badge-status");
    expect(toneOf("Lost")).toBe("badge badge-status");
    expect(toneOf("Open")).toBe("badge badge-status");
  });

  it("reads a status this build has no word for as sent", () => {
    render(
      <LocaleProvider initial="vi">
        <DealStatusBadge status="paused" />
      </LocaleProvider>,
    );
    expect(screen.getByText("paused")).toBeTruthy();
  });
});
