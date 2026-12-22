// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import type { ExtensionDescriptor } from "@composition/extensions";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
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
) {
  const client = new QueryClient();
  client.setQueryData(["me"], meFixture(allow));
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider>
        <HomeSections
          parts={PARTS}
          registry={[TAILORED]}
          components={components}
        />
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
    expect(
      container.querySelector("[data-home-unit='quotes']"),
    ).not.toBeNull();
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
