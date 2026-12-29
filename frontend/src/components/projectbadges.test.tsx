/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { PROJECT_PHASES } from "../format/projectphase";
import { LocaleProvider } from "../i18n";
import { PhaseBadge } from "./projectbadges";

afterEach(cleanup);

function badgeFor(phase: (typeof PROJECT_PHASES)[number]): Element {
  const { container } = render(
    <LocaleProvider>
      <PhaseBadge phase={phase} />
    </LocaleProvider>,
  );
  const badge = container.querySelector(".badge");
  if (badge === null) throw new Error(`PhaseBadge drew no badge for ${phase}`);
  return badge;
}

// A phase names where the work is; it asks nothing of the reader, so no phase
// takes a tone, the closed one included.
it("draws every phase in the neutral tone", () => {
  for (const phase of PROJECT_PHASES) {
    expect([...badgeFor(phase).classList], phase).toEqual([
      "badge",
      "badge-status",
    ]);
    cleanup();
  }
});
