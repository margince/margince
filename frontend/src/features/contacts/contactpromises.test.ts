import { afterEach, describe, expect, it, vi } from "vitest";
import cases from "../../../../backend/internal/compose/contact360/testdata/claimstandsalone.json";
import type { components } from "../../api/schema";
import {
  claimStandsAlone,
  commitmentAnchor,
  showOpenWork,
} from "./contactpromises";

type Contact360 = components["schemas"]["Contact360"];
type ConversationClaim = components["schemas"]["ConversationClaim"];

// The client twin of claimStandsAlone in the contact360 compose package. Both
// read one table, so the page count and the server ranking keep one rule.
describe("claimStandsAlone", () => {
  it("reads a non-empty shared table", () => {
    expect(cases.length).toBeGreaterThan(0);
  });

  it.each(cases)("$name", ({ task, task_open, listed, stands_alone }) => {
    const claim: ConversationClaim = {
      id: "c-1",
      kind: "commitment_ours",
      body: "Send the quote",
      source_activity_id: "a-1",
      source_quote: "I will send the quote.",
      occurred_precision: "instant",
      status: "open",
      needs_review: false,
      task_activity_id: task,
      ...(task_open === null ? {} : { task_open }),
    };
    expect(claimStandsAlone(claim, new Set(listed))).toBe(stands_alone);
  });
});

// "Open the tasks" leads to a row the Commitments card renders. A newer
// finding awaiting review has no row, so the button passes over it.
describe("showOpenWork", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const promise = (id: string, needsReview: boolean): ConversationClaim => ({
    id,
    kind: "commitment_ours",
    body: "Send the quote",
    source_activity_id: "a-1",
    source_quote: "I will send the quote.",
    occurred_precision: "instant",
    status: "open",
    needs_review: needsReview,
  });

  it("passes over a newer claim awaiting review to the admitted promise", () => {
    const getElementById = vi.fn(() => null);
    vi.stubGlobal("document", { getElementById });
    const view: Contact360 = {
      as_of: "2026-08-13T09:00:00Z",
      contact: {
        id: "p-1",
        full_name: "Dana Buyer",
        source: "manual",
        captured_by: "human:u-1",
        created_at: "2026-08-10T09:00:00Z",
        updated_at: "2026-08-10T09:00:00Z",
      },
      sections_omitted: [],
      next_steps: { data: [], page: { has_more: false } },
      claims: [promise("c-review", true), promise("c-admitted", false)],
    };

    showOpenWork(view);

    expect(getElementById).toHaveBeenCalledWith(commitmentAnchor("c-admitted"));
  });
});
