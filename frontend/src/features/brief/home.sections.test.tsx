// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import type { ExtensionDescriptor } from "@composition/extensions";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { meFixture } from "../../testing/mefixture";
import { DailyOther } from "./daily.other";
import { HomeSections } from "./home.sections";

afterEach(cleanup);

const PARTS = {
  meetings: <p>core meetings</p>,
  win: <p>core win</p>,
  work_queue: <p>core work queue</p>,
  pipeline: <p>core pipeline</p>,
  leads: <p>core leads</p>,
  other_work: <p>core other work</p>,
};

const TAILORED: ExtensionDescriptor = {
  name: "quotes",
  title: "",
  summary: "",
  verbs: [],
  entries: [],
  panels: [],
  secretScope: "",
  home: {
    changes: [
      { action: "hide", section: "leads", reason: "r" },
      { action: "move", section: "other_work", reason: "r" },
      {
        action: "add",
        after: "work_queue",
        export: "QuoteList",
        object: "ext_quotes_quote",
        reason: "r",
      },
    ],
  },
};

function drawn(
  allow: Parameters<typeof meFixture>[0],
  components: Parameters<typeof HomeSections>[0]["components"],
  unit = TAILORED,
  parts = PARTS,
) {
  const client = new QueryClient();
  client.setQueryData(["me"], meFixture(allow));
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider>
        <HomeSections parts={parts} registry={[unit]} components={components} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const order = (container: HTMLElement) =>
  Array.from(container.querySelectorAll("p, [data-home-unit] p")).map(
    (node) => node.textContent,
  );

describe("Home's front page", () => {
  it("draws the core sections as the unit hid, moved and added them", () => {
    const { container } = drawn(
      { allow: { ext_quotes_quote: ["read"] } },
      { quotes: { QuoteList: () => <p>unit quotes</p> } },
    );
    expect(order(container)).toEqual([
      "core other work",
      "core meetings",
      "core win",
      "core work queue",
      "unit quotes",
      "core pipeline",
    ]);
    expect(container.querySelector("[data-home-unit='quotes']")).not.toBeNull();
  });

  it("draws the core's own order for a reader who may not read the unit's object", () => {
    const { container } = drawn(
      { allow: {} },
      { quotes: { QuoteList: () => <p>unit quotes</p> } },
    );
    expect(order(container)).not.toContain("unit quotes");
    expect(order(container)).toContain("core pipeline");
  });

  it("keeps a unit section's failure inside that section, behind the core's retry", () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const Broken = () => {
      throw new Error("a unit's render bug");
    };
    const { container } = drawn(
      { allow: { ext_quotes_quote: ["read"] } },
      { quotes: { QuoteList: Broken } },
    );
    expect(screen.getByText(en["card.errorTitle"])).toBeTruthy();
    expect(order(container)).toContain("core pipeline");
    vi.restoreAllMocks();
  });
});

it.each([
  ["pipeline", true, false, true],
  ["work_queue", false, true, true],
  ["pipeline", true, true, false],
  ["work_queue", true, true, false],
  ["both", true, true, true],
  ["neither", true, true, false],
] as const)(
  "keeps one task reachable when hiding %s (deal %s, featured %s)",
  (hidden, linked, featured, expected) => {
    const task = taskRow("t", "Send the quote");
    const row = dealRow("quote", "act_now", {
      counts_for_today: true,
      action: {
        kind: "create_task",
        label: { verb: "Quote" },
        task_id: task.id,
      },
    });
    const unit = {
      ...TAILORED,
      home: {
        changes: (["pipeline", "work_queue"] as const)
          .filter((section) => hidden === "both" || hidden === section)
          .map((section) => ({
            action: "hide" as const,
            section,
            reason: "Use a custom overview",
          })),
      },
    };
    const read = { pending: false, refreshFailed: false, onRetry: vi.fn() };
    drawn({ allow: {} }, {}, unit, {
      ...PARTS,
      other_work: (
        <DailyOther
          data={homeDeals(linked ? [row] : [], [task])}
          read={read}
          featured={new Set(featured ? [task.id] : [])}
        />
      ),
    });
    if (!expected) {
      expect(screen.queryByText(en["daily.other.title"])).toBeNull();
      return;
    }
    fireEvent.click(screen.getByRole("button", { expanded: false }));
    expect(screen.getByRole("group", { name: task.title })).toBeTruthy();
  },
);
