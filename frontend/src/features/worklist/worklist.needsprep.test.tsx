// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { meetingRow } from "../../testing/brief.fixtures";
import { render } from "../../testing/brief.testkit";
import { WorklistRow } from "./worklist.row";

// A meeting nothing is prepared for, on the row.
//
// The server decides readiness, and `meeting_unprepared` reaches the client as a
// reason like any other. The row says it once, in words of its own.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a meeting with nothing prepared", () => {
  it("says so on its second line", () => {
    render(<WorklistRow item={meetingRow("m1", false)} owner="" />);

    expect(screen.getByText(new RegExp(en["worklist.needsPrep"]))).toBeTruthy();
  });

  // The same fact in the phrase line as well would be the row making one
  // finding look like two.
  it("does not also say it in the line of reasons", () => {
    render(<WorklistRow item={meetingRow("m1", false)} owner="" />);

    expect(
      screen.queryByText(new RegExp(en["worklist.because.meeting_unprepared"])),
    ).toBeNull();
  });

  it("says nothing about prep on a meeting that has some", () => {
    render(<WorklistRow item={meetingRow("m1", true)} owner="" />);

    expect(screen.queryByText(new RegExp(en["worklist.needsPrep"]))).toBeNull();
  });

  // The other reason is `quiet_days`: `meeting_soon` is the clock beside the row.
  it("keeps the other reason beside it", () => {
    const item = meetingRow("m1", false);
    render(
      <WorklistRow
        item={{
          ...item,
          because: [
            ...item.because,
            { kind: "quiet_days", value: { kind: "days", days: 12 } },
          ],
        }}
        owner=""
      />,
    );

    expect(screen.getByText(new RegExp(en["worklist.needsPrep"]))).toBeTruthy();
    expect(screen.getByText(/12/)).toBeTruthy();
  });
});
