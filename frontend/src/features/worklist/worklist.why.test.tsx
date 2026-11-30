// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A row's Details say what happened, what waiting costs and what to do, and
// leave out how the row ranks against the queue.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { installFetchStub, meRoute } from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { WorklistWhy } from "./worklist.why";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ALICE = {
  id: "0198c4f1-2b6a-7c3d-9e0f-00000000a11c",
  label: "Alice Müller",
  touch: {
    last_inbound_at: "2026-11-08T09:52:00Z",
    last_inbound_precision: "instant" as const,
    last_outbound_at: "2026-10-29T09:52:00Z",
    last_outbound_precision: "instant" as const,
  },
};

async function why(item: WorklistItem) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
  renderWithQueryClient(<WorklistWhy item={item} />);
  // An absence below must not pass while a section is still loading.
  await waitFor(() =>
    expect(document.querySelector('[aria-busy="true"]')).toBeNull(),
  );
}

describe("a row's Details", () => {
  it("name the automation that stopped and what the reader believes", async () => {
    await why(
      row({
        id: "run-1",
        source: "automation_run",
        category: "system",
        level: 2,
        consequence: "you_believe_it_happened",
        occurred_at: "2026-11-09T06:00:00Z",
        cause_label: "Welcome sequence",
        detail: "The mailbox it sends from is disconnected.",
        because: [{ kind: "repeated_failure" }],
      }),
    );
    expect(
      screen.getByText(/^The automation Welcome sequence stopped on /),
    ).toBeVisible();
    expect(
      screen.getByText(en["worklist.consequence.you_believe_it_happened"]),
    ).toBeVisible();
  });

  it("say a buyer wrote last, that they keep waiting, and who to reply to", async () => {
    await why(
      row({
        id: "wait-1",
        source: "customer_waiting",
        category: "customer_waiting",
        level: 1,
        consequence: "buyer_waits",
        occurred_at: "2026-11-07T08:15:00Z",
        because: [
          { kind: "buyer_wrote_last" },
          { kind: "waiting_days", value: { kind: "days", days: 3 } },
        ],
        contact: ALICE,
      }),
    );
    expect(
      screen.getByText(/^Alice Müller wrote on .*, and nobody has answered/),
    ).toBeVisible();
    expect(
      screen.getByText("Alice Müller keeps waiting for an answer."),
    ).toBeVisible();
    expect(screen.getByText("Reply to Alice Müller.")).toBeVisible();
  });

  it("keep only the next step of a deal's ask, since the figures say what happened", async () => {
    await why(
      row({
        id: "deal-1",
        source: "deal_at_risk",
        category: "deals_at_risk",
        level: 3,
        consequence: "deal_drifts",
        subject: {
          type: "deal",
          id: "0198c4f1-2b6a-7c3d-9e0f-0000000dea11",
          label: "Depot rollout",
        },
        deal: {
          amount_minor: 5_800_000,
          currency: "EUR",
          expected_close_date: "2026-12-15",
        },
        because: [
          { kind: "quiet_days", value: { kind: "days", days: 18 } },
          { kind: "no_next_step" },
        ],
      }),
    );
    expect(screen.getByText(/^Depot rollout: €58,000/)).toBeVisible();
    expect(screen.getByText("Depot rollout keeps drifting.")).toBeVisible();
    expect(
      screen.getByText("Open Depot rollout and plan the next step."),
    ).toBeVisible();
  });

  it("show only the ask for a row that is ranked and has nothing else to say", async () => {
    await why(
      row({
        source: "dedupe_candidate",
        category: "decisions",
        consequence: "data_drifts",
        because: [{ kind: "material" }, { kind: "routine" }],
      }),
    );
    expect(screen.getByText(en["worklist.ask.dedupe_candidate"])).toBeVisible();
    expect(
      screen.queryByRole("list", { name: en["worklist.why.reasons"] }),
    ).toBeNull();
    expect(screen.queryByText(en["worklist.why.happened"])).toBeNull();
  });
});
