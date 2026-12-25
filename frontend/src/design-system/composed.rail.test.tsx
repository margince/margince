// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { RecordView } from "./recordview";

afterEach(cleanup);

// The rail says who wrote before a reader reads a word. A change the agent made
// carries the violet mark, and a change a contact made the hollow one. A thing
// that was said has the solid one. Held on the class the sheet colours by.
describe("the timeline's rail marks who wrote", () => {
  it("draws an agent's change violet, a contact's hollow, and an exchange solid", () => {
    const { container } = render(
      <RecordView
        identity="r-1"
        name="Anna Weber"
        // No date is asserted here: the rail's marks are what is under test,
        // and the zone is only the shape the view requires.
        zone={browserZone()}
        timeline={[
          {
            id: "agent",
            kind: "change",
            title: "Owner set to Carol",
            atIso: "2026-06-12T09:00:00Z",
            atPrecision: "instant",
            provenance: { kind: "agent", agent: "capture" },
          },
          {
            id: "human",
            kind: "change",
            title: "Lifecycle set to Customer",
            atIso: "2026-06-13T09:00:00Z",
            atPrecision: "instant",
            provenance: { kind: "human", self: true },
          },
          {
            id: "said",
            kind: "email",
            title: "Re: fleet retrofit offer",
            atIso: "2026-06-14T09:00:00Z",
            atPrecision: "instant",
            provenance: { kind: "human", self: true },
          },
        ]}
      />,
    );
    const marks = Array.from(container.querySelectorAll(".tl-dot")).map(
      (dot) => dot.className,
    );
    expect(marks).toEqual([
      "tl-dot tl-dot-agent",
      "tl-dot tl-dot-quiet",
      "tl-dot",
    ]);
  });
});
