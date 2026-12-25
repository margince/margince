/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../i18n/en";
import { EvidenceLine } from "./focuscard.evidence";

afterEach(cleanup);

it.each([
  ["model", true],
  ["deterministic", false],
  [undefined, false],
] as const)("tints Margince's badge for the writer %s: %s", (writtenBy, ai) => {
  render(
    <EvidenceLine
      evidence={{ head: "Note · 25 Nov", byMargince: true, writtenBy }}
    />,
  );
  const badge = screen.getByText(en["agentJob.margince"]).closest(".badge");
  expect(badge?.classList.contains("badge-ai")).toBe(ai);
});
