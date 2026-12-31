/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  company,
  jsonResponse,
  renderRail,
  stub,
  view,
} from "./companyrail.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Ask in the company's side column", () => {
  it("stands above About and opens what an answer cites", async () => {
    const user = userEvent.setup();
    const openReceipt = vi.fn();
    stub({
      "/ask": () =>
        jsonResponse({
          company_id: "o-1",
          question: "whats_open",
          generated_at: "2026-06-01T09:00:00Z",
          generated_by: "model",
          sentences: [
            {
              text: "The depot rollout waits for a quote.",
              evidence: [{ entity_type: "fact", entity_id: "f-1" }],
            },
          ],
        }),
    });
    renderRail({ onOpenReceipt: openReceipt });

    const [first] = screen.getAllByRole("heading");
    expect(first?.textContent).toBe(en["co.assistant.title"]);
    await user.click(
      screen.getByRole("button", { name: en["co.ask.q.whats_open"] }),
    );
    await user.click(await screen.findByRole("button", { name: /fact/i }));

    expect(openReceipt).toHaveBeenCalledOnce();
  });

  it("is not offered on an archived company", () => {
    stub();
    renderRail({
      view: view({
        company: { ...company, archived_at: "2026-06-03T08:00:00Z" },
      }),
    });

    expect(
      screen.queryByRole("button", { name: en["co.ask.q.whats_open"] }),
    ).toBeNull();
  });
});
