// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { taskRow } from "../testing/brief.fixtures";
import { panelFor, salesAction } from "./salesactions";
import { WORKLIST_KINDS } from "./worklistkinds.gen";

it.each([
  ["reply", "conversation"],
  ["follow_up", "conversation"],
  ["new_email", "conversation"],
  ["coordinate", "coordinate"],
  ["meeting", "appointment"],
  ["call", "appointment"],
  ["complete", "work"],
  ["decide", "decision"],
] as const)("routes %s through the %s controls", (intent, panel) => {
  expect(salesAction(intent)?.panel).toBe(panel);
});

it("covers every generated kind and refuses unknown kinds and intents", () => {
  const row = taskRow("a", "Send terms");
  for (const source of Object.keys(WORKLIST_KINDS)) {
    expect(panelFor(Object.assign({}, row, { source })), source).toBeDefined();
  }
  for (const value of ["future", "constructor", "__proto__"]) {
    expect(panelFor(Object.assign({}, row, { source: value }))).toBeUndefined();
    expect(
      panelFor(
        Object.assign({}, row, {
          move: { action: "draft_reply" as const, intent: value },
        }),
      ),
    ).toBeUndefined();
  }
});
