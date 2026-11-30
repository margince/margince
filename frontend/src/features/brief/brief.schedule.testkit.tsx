// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import { LocaleProvider } from "../../i18n";

// The mailbox roster says whether this reader may connect a calendar at all,
// and an unanswered one has not said yet.
export type Roster = "captures" | "refused" | "unanswered";

/** Draws a schedule panel; a QueryClient because the next meeting names its records through `EntityRef`. */
export function draw(node: ReactNode, roster: Roster = "captures") {
  vi.stubGlobal(
    "fetch",
    vi.fn(() =>
      roster === "unanswered"
        ? new Promise<Response>(() => {})
        : Promise.resolve(
            Response.json({
              data: [],
              providers: [],
              seat_capture: { allowed: roster === "captures" },
            }),
          ),
    ),
  );
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>,
  );
}
