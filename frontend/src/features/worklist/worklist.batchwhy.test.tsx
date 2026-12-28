// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A folded group opened in the detail pane names its members and leads to
// where they are answered.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { installFetchStub, meRoute } from "../../testing/story-utils";
import { WorklistDetailPane } from "./taskdetailmodal";
import { row } from "./worklist.fixtures";

type Batch = components["schemas"]["WorklistBatch"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function group(over: Partial<Batch> & Pick<Batch, "key">) {
  return row({
    id: over.key,
    source: "batch",
    category: over.key === "system_incident" ? "system" : "decisions",
    level: 6,
    consequence: "data_drifts",
    because: [{ kind: "routine" }],
    actions: [],
    batch: {
      count: 3,
      sample: ["a.example", "b.example", "c.example"],
      ...over,
    },
  });
}

function open(item: ReturnType<typeof group>) {
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
  return renderWithQueryClient(<WorklistDetailPane item={item} />);
}

describe("a group in the detail pane", () => {
  it("names its members and says how many more it holds", () => {
    const { container } = open(group({ key: "domain_questions", count: 24 }));
    expect(container.textContent).toContain("a.example");
    expect(container.textContent).toContain("and 21 more");
    expect(screen.getByRole("button", { name: "Review" })).toBeVisible();
  });

  it("keeps the floor mark when the count was cut short", () => {
    open(group({ key: "duplicates", count: 200, at_least: true }));
    expect(screen.getByText("and 197+ more")).toBeVisible();
  });

  it("offers Review and no empty member list without a sample", () => {
    const { container } = open(group({ key: "duplicates", sample: [] }));
    expect(screen.getByRole("button", { name: "Review" })).toBeVisible();
    expect(container.querySelector("ul")).toBeNull();
    expect(container.querySelector(".work-detail-verbs")).toBeNull();
  });

  it("opens the domain list from a domain group", async () => {
    open(group({ key: "domain_questions" }));
    await userEvent.click(screen.getByRole("button", { name: "Review" }));
    expect(
      await screen.findByText(en["worklist.domainReview.title"]),
    ).toBeVisible();
  });

  it("opens the reader's own Decisions view from a duplicates group", async () => {
    open(group({ key: "duplicates", count: 24 }));
    await userEvent.click(screen.getByRole("button", { name: "Review" }));
    await waitFor(() => {
      expect(globalThis.location.hash).toContain("queue_scope=mine");
    });
    expect(globalThis.location.hash).toContain("queue_view=decisions");
  });

  it("opens the System view from an incident group", async () => {
    open(group({ key: "system_incident" }));
    await userEvent.click(screen.getByRole("button", { name: "Review" }));
    await waitFor(() => {
      expect(globalThis.location.hash).toContain("queue_view=system");
    });
  });

  const KEYS: Record<Batch["key"], true> = {
    likely_automated: true,
    company_match: true,
    uncertain_contact: true,
    duplicates: true,
    held_draft: true,
    system_incident: true,
    domain_questions: true,
  };
  it.each(Object.keys(KEYS) as Batch["key"][])(
    "gives %s a Review button and text",
    (key) => {
      const { container } = open(group({ key, sample: [] }));
      expect(screen.getByRole("button", { name: "Review" })).toBeVisible();
      expect(container.textContent?.trim()).not.toBe("");
    },
  );
});
