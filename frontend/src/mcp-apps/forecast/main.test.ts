// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { de } from "../../i18n/de";
import { en } from "../../i18n/en";
import { expectReadable } from "../readable.testkit";
import { compactMoney } from "../values";
import { speak } from "../words.testkit";
import { checksFixture, movementFixture, readingsFixture } from "./fixture";

const asked: string[] = [];

vi.mock("../actions", () => ({
  askAssistant: (text: string) => {
    asked.push(text);
  },
}));

const { render } = await import("./main");

function mount(data: unknown): HTMLElement {
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  render(root, data, []);
  return root;
}

const lead = (root: HTMLElement) =>
  root.querySelector(".view-hero-figure")?.textContent;
const bars = (root: HTMLElement) =>
  [...root.querySelectorAll(".view-bar")].map((b) => ({
    label: b.querySelector(".view-bar-label")?.textContent,
    figure: b.querySelector(".view-bar-figure")?.textContent,
    width: b.querySelector<HTMLElement>(".view-share span")?.style.width,
  }));

afterEach(() => {
  vi.restoreAllMocks();
});

beforeEach(() => {
  asked.length = 0;
});

describe("the forecast card for a period's readings", () => {
  it("leads with the weighted figure and draws each reading against the open pipeline", () => {
    const root = mount(readingsFixture.data);
    expectReadable(root);
    expect(root.querySelector("h1")?.textContent).toBe("The forecast");
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "2026-10-01 to 2026-12-31",
    );
    expect(lead(root)).toBe(`${compactMoney(7_300_000, "EUR")}weighted`);
    expect(bars(root)).toEqual([
      { label: "Won", figure: compactMoney(4_000_000, "EUR"), width: "33%" },
      {
        label: "Likely",
        figure: compactMoney(6_500_000, "EUR"),
        width: "54%",
      },
      { label: "Open", figure: compactMoney(12_000_000, "EUR"), width: "100%" },
    ]);
    expect(root.querySelector(".readings-floor")?.textContent).toBe(
      "2 of 14 deals have no amount and are in no total.",
    );
  });

  it("states the gap itself when the server sent no note", () => {
    const { coverage_note: _, ...bare } = readingsFixture.data as Record<
      string,
      unknown
    >;
    const root = mount(bare);
    expect(root.querySelector(".readings-floor")?.textContent).toBe(
      "2 of 14 deals have no amount yet.",
    );
  });

  it("asks the assistant what moved the period", () => {
    const root = mount(readingsFixture.data);
    root.querySelector<HTMLButtonElement>(".row-action")?.click();
    expect(asked).toEqual([
      expect.stringContaining("2026-10-01 to 2026-12-31"),
    ]);
  });
});

describe("the forecast card for a movement", () => {
  it("states the change and its causes as shares of the opening, biggest first", () => {
    const root = mount(movementFixture.data);
    expectReadable(root);
    expect(root.querySelector("h1")?.textContent).toBe("Forecast changes");
    expect(lead(root)).toBe("+12%since the opening snapshot");
    expect(root.querySelector(".view-hero-sentence")?.textContent).toBe(
      "New deals moved it most.",
    );
    expect(bars(root).map((b) => [b.label, b.figure])).toEqual([
      ["New deals (2 deals)", "+20%"],
      ["Pushed out of the period (1 deal)", "-10%"],
      ["Value changes (1 deal)", "+2%"],
    ]);
  });

  it("names no money, because the answer carries no currency", () => {
    const root = mount(movementFixture.data);
    expect(root.textContent).not.toMatch(/€|EUR/);
  });

  it("counts deals when the opening figure was nothing", () => {
    const root = mount({
      ...(movementFixture.data as object),
      opening_minor: 0,
    });
    expect(lead(root)).toBe("4deals moved");
    expect(bars(root)[0]?.figure).toBe("2");
  });
});

describe("the forecast card for the input checks", () => {
  it("gives the verdict and how much was read", () => {
    const root = mount(checksFixture.data);
    expectReadable(root);
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "Ready, with exceptions",
    );
    expect(root.querySelector(".intro")?.textContent).toBe(
      "The check read 14 deals.",
    );
  });
});

describe("the forecast card when records moved after the check", () => {
  it("says the verdict may no longer hold instead of stating it as current", () => {
    const root = mount({
      ...(checksFixture.data as object),
      readiness: "ready",
      freshness: { state: "out_of_date", changed_deals: 2 },
    });
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "Out of date",
    );
    expect(root.querySelector(".intro")?.textContent).toBe(
      "Records changed after the last check read them (2 deals), so its result, ready, may no longer hold. The check read 14 deals.",
    );
  });
});

describe("the forecast card for a caller who cannot open every deal", () => {
  it("says the totals leave those deals out", () => {
    const root = mount({
      ...(readingsFixture.data as object),
      scope_limited: true,
    });
    expect(root.textContent).toContain(
      "Deals you cannot open are left out of these totals.",
    );
  });

  it("says nothing of it when every deal counts", () => {
    expect(mount(readingsFixture.data).textContent).not.toContain(
      "left out of these totals",
    );
  });
});

describe("the forecast card for the open findings", () => {
  it("lists each finding with what is at stake", () => {
    const root = mount({
      data: [
        {
          type: "stale_close_date",
          severity: "high",
          affected_minor: 1_200_000,
          currency: "EUR",
        },
        { type: "missing_amount", severity: "low" },
      ],
    });
    expectReadable(root);
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "2 findings",
    );
    const lines = [...root.querySelectorAll(".context-line")].map(
      (line) => line.textContent,
    );
    expect(lines).toEqual([
      `Stale close dateHigh, ${compactMoney(1_200_000, "EUR")} at stake`,
      "Missing amountLow",
    ]);
  });
});

describe("the forecast card for the sources a check read", () => {
  it("names each source and how far it was read", () => {
    const root = mount({
      as_of: "2026-10-30T03:00:00Z",
      sources: [
        { source: "deals", state: "checked", checked_through: "2026-10-29" },
        { source: "signals", state: "unreadable" },
      ],
    });
    expectReadable(root);
    const metas = [...root.querySelectorAll(".context-line .meta")].map(
      (m) => m.textContent,
    );
    expect(metas[0]).toMatch(/^Checked through /);
    expect(metas[1]).toBe("Unreadable");
  });
});

describe("an answer the card does not know", () => {
  it("says there is nothing to show", () => {
    expect(mount({ something: "else" }).querySelector("h1")?.textContent).toBe(
      "Nothing to show",
    );
  });
});

describe("the forecast card in the host's language", () => {
  it("draws the checks card in German, with the deal count and the stale warning", () => {
    speak("de-DE");
    const root = mount({
      ...(checksFixture.data as object),
      readiness: "ready",
      freshness: { state: "out_of_date", changed_deals: 1 },
    });
    expect(root.querySelector("h1")?.textContent).toBe(
      "Die Grundlagen der Prognose",
    );
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "Veraltet",
    );
    expect(root.querySelector(".intro")?.textContent).toContain("(1 Deal)");
    expect(root.querySelector(".intro")?.textContent).toContain(
      "Die Prüfung hat 14 Deals gelesen.",
    );
  });

  it("draws the movement card in Vietnamese and keeps the prompt in English", () => {
    speak("vi");
    const root = mount(readingsFixture.data);
    expect(root.querySelector("h1")?.textContent).toBe("Dự báo");
    root.querySelector<HTMLButtonElement>(".row-action")?.click();
    expect(asked[0]).toMatch(/^What moved my forecast for /);
  });

  it("says the forecast is unchanged when no cause moved it", () => {
    const root = mount({ ...(movementFixture.data as object), buckets: [] });
    expect(root.querySelector(".view-hero-sentence")?.textContent).toBe(
      "Forecast unchanged",
    );
  });
});

describe("the forecast card's counts and empty states", () => {
  const verdictOnly = { readiness: "ready", freshness: { state: "current" } };

  it("counts zero deals, and states nothing about a count the answer lacks", () => {
    expect(
      mount({ ...verdictOnly, eligible_deals: 0 }).querySelector(".intro")
        ?.textContent,
    ).toBe("The check read 0 deals.");
    expect(
      mount({ ...verdictOnly, eligible_deals: 1 }).querySelector(".intro")
        ?.textContent,
    ).toBe("The check read 1 deal.");
    const missing = mount(verdictOnly);
    expect(missing.querySelector(".intro")).toBeNull();
    expect(missing.querySelector(".panel-body")).toBeNull();
    expect(missing.querySelector(".panel-head .badge")?.textContent).toBe(
      "Ready",
    );
  });

  it("keeps an incomplete check as its own outcome", () => {
    const root = mount({ readiness: "unknown", eligible_deals: 3 });
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "Not checked",
    );
    expect(root.querySelector(".intro")?.textContent).toBe(
      "Check incomplete The check read 3 deals.",
    );
  });

  it("keeps the heading and the count when no finding is open, with no body", () => {
    const root = mount({ data: [] });
    expect(root.querySelector("h1")?.textContent).toBe("Items to review");
    expect(root.querySelector(".panel-head .badge")?.textContent).toBe(
      "0 findings",
    );
    expect(root.querySelector(".panel-body")).toBeNull();
  });

  it("omits the Sources card when there is no source and no date", () => {
    const root = mount({ sources: [] });
    expect(root.querySelector("h1")?.textContent).toBe("Nothing to show");
    expect(root.textContent).not.toContain("Sources");
  });

  it("keeps the Sources card when the check has a date and no source", () => {
    const root = mount({ sources: [], as_of: "2026-12-01T00:00:00Z" });
    expect(root.querySelector("h1")?.textContent).toBe("Sources");
    expect(root.querySelector(".panel-body")).toBeNull();
  });

  it("keeps distinct source states distinct", () => {
    const root = mount({
      as_of: "2026-12-01T00:00:00Z",
      sources: [
        {
          source: "crm_deals",
          state: "checked",
          checked_through: "2026-11-30T00:00:00Z",
        },
        { source: "billing", state: "failed" },
        { source: "calendar", state: "stale" },
      ],
    });
    expect(
      [...root.querySelectorAll(".context-line .meta")].map(
        (n) => n.textContent,
      ),
    ).toEqual([
      "Checked through 2026-11-30",
      "Failed",
      en["analytics.covStale"],
    ]);
  });
});

describe("the forecast card's server words in the host's language", () => {
  it("draws known check types, severities, sources and states in German", () => {
    speak("de-DE");
    const lines = (data: unknown) =>
      [...mount(data).querySelectorAll(".context-line")].map(
        (line) => line.textContent,
      );
    expect(lines({ data: [{ type: "close_past", severity: "high" }] })).toEqual(
      [`${de["review.closePast"]}${de["review.severityHigh"]}`],
    );
    expect(
      lines({
        sources: [
          { source: "mail", state: "stale" },
          { source: "calendar", state: "unavailable" },
          { source: "offers", state: "constructor" },
        ],
      }),
    ).toEqual([
      `${upperFirst(de["review.source.mail"])}${de["analytics.covStale"]}`,
      `${upperFirst(de["review.source.calendar"])}${de["analytics.covUnavailable"]}`,
      `${upperFirst(de["review.source.offers"])}Constructor`,
    ]);
    expect(de["analytics.covStale"]).not.toBe(de["analytics.covUnavailable"]);
  });
});

const upperFirst = (text: string) =>
  text.charAt(0).toUpperCase() + text.slice(1);

describe("a decision in the findings card", () => {
  it("says why no rule settles the deal and when it is looked at again", () => {
    const root = mount({
      data: [
        {
          type: "deal_undecided",
          severity: "medium",
          observed: { reason: "cold_outreach", days: 75 },
          review_at: "2026-12-01T09:00:00Z",
        },
      ],
    });
    expect(root.textContent).toContain("No progress for 75 days");
    expect(root.textContent).toContain(
      en["review.decision.reviewOn"].replace("{date}", ""),
    );
  });
});
