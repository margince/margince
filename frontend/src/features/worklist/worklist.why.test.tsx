// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A row's Details say what happened, what waiting costs and what to do, and
// leave out how the row ranks against the queue.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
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

function blankParagraphs(container: HTMLElement) {
  return [...container.querySelectorAll("p")].filter(
    (paragraph) => !paragraph.textContent?.trim(),
  );
}

function whyIn(item: WorklistItem) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
  return renderWithQueryClient(<WorklistWhy item={item} />);
}

function why(item: WorklistItem) {
  whyIn(item);
}

describe("a row's Details", () => {
  it("name the automation that stopped and what the reader believes", () => {
    why(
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
    expect(screen.queryByText(en["worklist.why.consequence"])).toBeNull();
    expect(screen.queryByText(/believe/)).toBeNull();
  });

  it("say a buyer wrote last, and add neither a prediction nor the reply the buttons offer", () => {
    why(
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
    expect(screen.queryByText(/keeps waiting/)).toBeNull();
    expect(screen.queryByText("Reply to Alice Müller.")).toBeNull();
    expect(screen.queryByText(en["worklist.why.todo"])).toBeNull();
  });

  it("leave a deal's figures to say what happened, with no prediction or step", () => {
    why(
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
    expect(screen.queryByText("Depot rollout keeps drifting.")).toBeNull();
    expect(screen.queryByText(/plan the next step/)).toBeNull();
  });

  it("show only the ask for a row that is ranked and has nothing else to say", () => {
    why(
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

  it("keep the legal deadline beside the event it belongs to", () => {
    why(
      row({
        id: "dsr-1",
        source: "customer_waiting",
        category: "customer_waiting",
        consequence: "legal_deadline_missed",
        occurred_at: "2026-11-07T08:15:00Z",
        contact: ALICE,
      }),
    );
    const warning = screen.getByText(
      en["worklist.consequence.legal_deadline_missed"],
    );
    expect(warning.closest("ul")).toHaveTextContent(/Alice Müller wrote on/);
    expect(screen.queryByText(en["worklist.why.consequence"])).toBeNull();
  });

  it("keep the legal deadline when the row has no event, without a heading", () => {
    const { container } = whyIn(
      row({
        id: "dsr-2",
        source: "dsr",
        category: "decisions",
        consequence: "legal_deadline_missed",
      }),
    );
    expect(
      screen.getByText(en["worklist.consequence.legal_deadline_missed"]),
    ).toBeVisible();
    expect(screen.queryByText(en["worklist.why.happened"])).toBeNull();
    expect(blankParagraphs(container)).toEqual([]);
  });

  it("keep one address check for a bounce, with the event that says it bounced", () => {
    why(
      row({
        id: "bounce-1",
        source: "bounce",
        category: "system",
        consequence: "customer_never_received",
        occurred_at: "2026-11-09T06:00:00Z",
        contact: ALICE,
      }),
    );
    expect(
      screen.getByText(/^An email to Alice Müller bounced on /),
    ).toBeVisible();
    expect(
      screen.getAllByText(
        "Check the address for Alice Müller before resending.",
      ),
    ).toHaveLength(1);
    expect(screen.queryByText(/never received/)).toBeNull();
  });

  it("say an unsent email once, in the event, with no stock instruction", () => {
    const { container } = whyIn(
      row({
        id: "unsent-1",
        source: "undelivered",
        category: "system",
        consequence: "customer_never_received",
        occurred_at: "2026-11-09T06:00:00Z",
        contact: ALICE,
      }),
    );
    expect(screen.getByText(/^An email to Alice Müller/)).toBeVisible();
    expect(screen.queryByText(en["worklist.ask.undelivered"])).toBeNull();
    expect(blankParagraphs(container)).toEqual([]);
  });

  it("keep the RSVP ask whole beside the meeting's event", () => {
    why(
      Object.assign(
        row({
          id: "rsvp-1",
          source: "customer_waiting",
          category: "customer_waiting",
          occurred_at: "2026-11-07T08:15:00Z",
          contact: ALICE,
        }),
        { email_summary: { calendar_invitation: true } },
      ),
    );
    expect(screen.getByText(en["worklist.ask.invitation"])).toBeVisible();
  });

  it("show no heading of its own over the next step", () => {
    why(
      row({
        id: "bounce-2",
        source: "bounce",
        category: "system",
        occurred_at: "2026-11-09T06:00:00Z",
        contact: ALICE,
      }),
    );
    expect(screen.queryByText(en["worklist.why.todo"])).toBeNull();
  });

  it("states the failure and the recovery once for an undated bounce", () => {
    why(
      row({ id: "b-3", source: "bounce", category: "system", contact: ALICE }),
    );
    expect(
      screen.getByText(
        "Email bounced. Check the address for Alice Müller before resending.",
      ),
    ).toBeVisible();
  });

  it("states an undated provider failure and its check once", () => {
    why(row({ id: "ai-1", source: "ai_work_health", category: "system" }));
    expect(screen.getAllByText(en["worklist.ask.ai_work_health"])).toHaveLength(
      1,
    );
  });

  it("states an undated failed history import, named or not, with its recovery", () => {
    const base = {
      id: "cap-1",
      source: "capture_health",
      kind: "backfill_failed",
      category: "system",
      connection: { provider: "gmail", medium: "mailbox" },
    } as const;
    why(row({ ...base, cause_label: "anna@example.com" }));
    expect(
      screen.getByText(
        "The mail history import for anna@example.com failed. Resume or restart the mailbox history import for anna@example.com in Settings.",
      ),
    ).toBeVisible();
    cleanup();
    why(row(base));
    expect(
      screen.getByText(
        "A mail history import failed. Resume or restart the mailbox history import in Settings.",
      ),
    ).toBeVisible();
  });
});
