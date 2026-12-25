/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { DealScreen } from "./deals";
import { deal, jsonResponse, render, stubBackend } from "./deals.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const REASON = "Nobody has been contacted yet. Open with the champion.";
// The step's title is the reason's last sentence: what to do.
const MOVE = "Open with the champion.";

it("offers its writer Not now on the deal's Focus card while the session is still loading", async () => {
  const current = deal({ id: "d1" });
  const backend = stubBackend([current], { single: current });
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.endsWith("/me")) {
        return new Promise<Response>(() => {});
      }
      if (url.includes("/deals/d1/status")) {
        return jsonResponse({
          deal_id: "d1",
          story: { sentences: [] },
          generated_at: "2026-08-24T00:00:00Z",
          generated_by: "deterministic",
          next: {
            action: "draft_email",
            reason: REASON,
            reason_by: "deterministic",
            evidence: [],
            fingerprint: "a".repeat(64),
          },
        });
      }
      return backend(input, init);
    },
  );
  render(<DealScreen id="d1" />);

  await screen.findByText(MOVE);
  expect(
    screen.getByRole("button", { name: en["record.setAside.verb"] }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: en["record.setAside.forMe"] }),
  ).toBeNull();
});
