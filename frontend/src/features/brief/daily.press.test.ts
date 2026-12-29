// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { parseBlock, tokenDecls } from "../../design-system/tokens-testing";
import { browserZone } from "../../format/timezone";
import {
  type PluralTranslator,
  type Translator,
  translate,
  translatePlural,
} from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { meetingRow } from "../../testing/brief.fixtures";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dailyFront } from "./daily.model";
import { pressEdition } from "./daily.press.edition";
import { pdfOf } from "./daily.press.pdf";
import { drawEdition, PAGE, pressLook } from "./daily.press.sheet";
import { LETTERS, LETTERS_BOX } from "./daily.wordmark.outline";

const t: Translator = (key, params) => translate("en", key, params);
const plural: PluralTranslator = (key, count, params) =>
  translatePlural("en", key, count, params);

const editionOf = (data: HomeDeals, stale = false) =>
  pressEdition(data, dailyFront(data, stale), {
    t,
    plural,
    locale: "en",
    zone: browserZone(),
    companyZone: browserZone(),
    now: 0,
    date: "Monday, 31 August 2026",
    edition: "Your edition",
  });

describe("pressEdition", () => {
  it("prints the same counts and supporting reason for the second choice", () => {
    const first = "01a00000-aaaa-7000-8000-000000000001";
    const next = "01a00000-aaaa-7000-8000-000000000002";
    const edition = editionOf(
      homeDeals([dealRow(first, "act_now"), dealRow(next, "review")], [], {
        review: {
          coverage: "complete",
          first: `deal:${first}`,
          decisions: [
            {
              obligation: `deal:${first}`,
              action: "act",
              why: "Send the signed order.",
            },
            {
              obligation: `deal:${next}`,
              action: "check",
              headline: "Confirm the delivery date.",
              why: "The site closes on Friday.",
            },
          ],
        },
      }),
    );
    expect(edition.dek).toContain("AI review · 1 action · 1 check");
    expect(edition.columns[0]?.rows[0]?.[1]).toContain(
      "The site closes on Friday.",
    );
  });

  it("keeps the review count off a live headline when an AI check follows", () => {
    const live = dealRow("01a00000-aaaa-7000-8000-000000000001", "act_now");
    const next = dealRow("01a00000-aaaa-7000-8000-000000000002", "review");
    const check = {
      obligation: `deal:${next.id}`,
      action: "check" as const,
      why: "Verify the order.",
    };
    const edition = editionOf(
      homeDeals([live, next], [], {
        plan: { mode: "personal", items: [check] },
        priority_order: [
          { origin: "live", obligation: `deal:${live.id}` },
          { origin: "reviewed", obligation: check.obligation },
        ],
      }),
    );
    expect(edition.headline).toBe(live.name);
    expect(edition.dek).not.toContain(t("daily.review.title"));
    expect(edition.columns[0]?.rows[0]?.[0]).toContain(check.why);
  });

  it("prints a masked amount as nothing at all", () => {
    const edition = editionOf(
      homeDeals([
        dealRow("open", "waiting"),
        dealRow("hidden", "waiting", { amount_masked: true }),
      ]),
    );
    const deals = edition.columns[2]?.rows ?? [];
    expect(deals.find(([name]) => name === "Deal open")?.[1]).toContain("€");
    expect(deals.find(([name]) => name === "Deal hidden")?.[1]).not.toMatch(
      /€|\d/,
    );
  });

  it("adds a table only for a list longer than its column", () => {
    const few = editionOf(homeDeals([dealRow("a", "waiting")]));
    expect(few.tables).toEqual([]);
    const many = editionOf(
      homeDeals(["a", "b", "c", "d", "e"].map((id) => dealRow(id, "waiting"))),
    );
    expect(many.tables.map((table) => table.title)).toEqual([
      t("daily.page.deals"),
    ]);
    expect(many.tables[0]?.rows).toHaveLength(5);
  });

  it("distinguishes leads with nothing due from a failed read", () => {
    const day = homeDeals([], [], {
      leads: { rows: [], folded: { count: 12 }, dormant_count: 45 },
    });
    expect(editionOf(day).columns[3]?.rows).toEqual([
      ["12 leads, nothing due", ""],
      ["45 dormant leads", ""],
    ]);
    const failed = editionOf({
      ...day,
      sections: { ...day.sections, leads: { state: "failed" } },
    });
    expect(failed.columns[3]?.empty).toBe(t("daily.press.unread"));
    expect(failed.columns[3]?.rows).toEqual([]);
  });

  it("prints a failed refresh of a quiet review as unread, not quiet", () => {
    const quiet = homeDeals([], [], {
      review: { coverage: "complete", decisions: [] },
    });
    const edition = editionOf(quiet, true);
    expect(edition.headline).toBe(t("home.sentence.unread"));
    expect(edition.columns[0]?.empty).toBe(t("home.sentence.unread"));
  });

  it("leads with the quiet line and says so when nothing is planned", () => {
    const edition = editionOf(
      homeDeals([], [], { review: { coverage: "complete", decisions: [] } }),
    );
    expect(edition.headline).toBe(t("daily.priority.quiet"));
    expect(edition.feature.title).toBe(t("daily.week.none"));
    expect(edition.columns.map((column) => column.rows.length)).toEqual([
      0, 0, 0, 0,
    ]);
  });
});

/**
 * What the press draws. happy-dom has no canvas, so a context that records each
 * fillText and filled path stands in there; every glyph is five points wide.
 */
function drawn(data: HomeDeals) {
  const said: string[] = [];
  const plates: { path: string; left: number; right: number }[] = [];
  const set: { font: string; spacing: string; drawn: boolean }[] = [];
  vi.stubGlobal(
    "Path2D",
    class {
      constructor(readonly path: string) {}
    },
  );
  let at = { x: 0, scale: 1 };
  const context = {
    font: "",
    letterSpacing: "0px",
    fillStyle: "",
    textAlign: "left",
    save: () => undefined,
    translate: (x: number) => {
      at = { x, scale: 1 };
    },
    scale: (scale: number) => {
      at = { ...at, scale };
    },
    fill: ({ path }: { path: string }) => {
      const left = at.x + LETTERS_BOX.x * at.scale;
      plates.push({
        path,
        left,
        right: left + LETTERS_BOX.width * at.scale,
      });
    },
    restore: () => undefined,
    fillRect: () => undefined,
    measureText: (words: string) => {
      setIn(false);
      return { width: words.length * 5 };
    },
    fillText: (words: string) => {
      setIn(true);
      said.push(words);
    },
  };
  const setIn = (drawn: boolean) =>
    set.push({ font: context.font, spacing: context.letterSpacing, drawn });
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(
    () => context as unknown as CanvasRenderingContext2D,
  );
  const ink = "#000";
  const pages = drawEdition(
    editionOf(data),
    {
      ink,
      muted: ink,
      green: ink,
      rule: ink,
      paper: ink,
      tint: ink,
      band: ink,
    },
    { serif: "Paper", sans: "Plain", serifSpacing: "-0.5em" },
  );
  return { said, plates, set, pages: pages.length };
}

const drawnWords = (data: HomeDeals) => drawn(data).said.join(" | ");

describe("the look of the press", () => {
  it("reads every ink, both faces and the serif's letter space from tokens the sheet declares", () => {
    const light = parseBlock(tokenDecls, ":root");
    const root = document.createElement("div");
    for (const [name, value] of Object.entries(light))
      root.style.setProperty(name, value);
    document.body.append(root);
    const { inks, faces } = pressLook(root);
    root.remove();
    expect(Object.values(inks)).not.toContain("");
    expect(faces).toEqual({
      serif: light["--fontFamilySerif"],
      sans: light["--fontFamilyBody"],
      serifSpacing: light["--letterSpacingSerif"],
    });
  });
});

describe("what the press draws", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });
  const failed = { state: "failed" as const, failed_sources: ["calendar"] };

  it("draws the nameplate from the screen's outlines on every page, and types it on none", () => {
    const rows = Array.from({ length: 12 }, (_, at) =>
      dealRow(`deal-${at}`, "act_now"),
    );
    const { said, plates, pages } = drawn(homeDeals(rows));
    expect(pages).toBeGreaterThan(1);
    expect(plates).toHaveLength(pages);
    for (const { path, left, right } of plates) {
      expect(path).toBe(LETTERS);
      expect((left + right) / 2).toBeCloseTo(PAGE.width / 2);
    }
    expect(said).not.toContain(t("daily.name"));
  });

  it("measures and draws the serif with its letter space, and the sans with none", () => {
    const { set } = drawn(homeDeals([dealRow("a", "act_now")]));
    const spacings = (face: string, drawn: boolean) =>
      new Set(
        set
          .filter((each) => each.font.endsWith(face) && each.drawn === drawn)
          .map((each) => each.spacing),
      );
    for (const drawn of [false, true]) {
      expect(spacings("Paper", drawn)).toEqual(new Set(["-0.5em"]));
      expect(spacings("Plain", drawn)).toEqual(new Set(["0px"]));
    }
  });

  it("never prints an unread calendar as a free day", () => {
    const empty = homeDeals();
    const drawn = drawnWords({
      ...empty,
      sections: { ...empty.sections, meetings: failed },
    });
    expect(drawn).toContain(t("daily.press.unread"));
    expect(drawn).not.toContain(t("daily.week.none"));
    expect(drawn).not.toContain(t("daily.priority.quiet"));
  });

  it("says a pending review is pending instead of calling the day quiet", () => {
    const drawn = drawnWords(
      homeDeals([], [], { review: { coverage: "pending", decisions: [] } }),
    );
    expect(drawn).toContain(t("homeReview.pending"));
    expect(drawn).not.toContain(t("daily.priority.quiet"));
  });

  it("prints leads folded for later as later, not as none", () => {
    const empty = homeDeals();
    const drawn = drawnWords({
      ...empty,
      leads: { rows: [], folded: { count: 2 } },
    });
    expect(drawn).toContain(
      plural("home.leads.laterUndated", 2, { count: "2" }),
    );
    expect(drawn).not.toContain(t("daily.leads.empty"));
  });

  it("says no more meetings when today's meetings are over", () => {
    const empty = homeDeals();
    const over = meetingRow("m1", true, "1970-01-01T00:00:00Z");
    const drawn = drawnWords({ ...empty, meetings: [over] });
    expect(drawn).toContain(t("daily.press.noMoreMeetings"));
    expect(drawn).not.toContain(t("daily.week.none"));
  });

  it("draws no figure for a masked amount", () => {
    const drawn = drawnWords(
      homeDeals([dealRow("hidden", "waiting", { amount_masked: true })]),
    );
    expect(drawn).toContain("Deal hidden");
    expect(drawn).not.toMatch(/€/);
  });
});

describe("pdfOf", () => {
  // A canvas stands in for the drawn page: happy-dom draws nothing, and the PDF
  // only needs a JPEG's bytes and size from it.
  const sheet = (bytes: number[]) =>
    ({
      width: 1190,
      height: 1684,
      toBlob: (done: (blob: Blob | null) => void) =>
        done(new Blob([new Uint8Array(bytes)], { type: "image/jpeg" })),
    }) satisfies Pick<HTMLCanvasElement, "width" | "height" | "toBlob">;

  it("writes one A4 page per sheet, with a cross-reference that points at each object", async () => {
    const pdf = await pdfOf(
      [sheet([0xff, 0xd8, 1]), sheet([0xff, 0xd8, 2])],
      "Margince Daily",
    );
    const body = new TextDecoder("latin1").decode(await pdf.arrayBuffer());
    expect(body.startsWith("%PDF-1.4")).toBe(true);
    expect(body).toContain("/Count 2");
    expect(body.match(/\/MediaBox \[0 0 595 842\]/g)).toHaveLength(2);
    const xref = Number(body.match(/startxref\n(\d+)/)?.[1]);
    expect(body.slice(xref, xref + 4)).toBe("xref");
    const offsets = [...body.matchAll(/^(\d{10}) 00000 n $/gm)].map((m) =>
      Number(m[1]),
    );
    offsets.forEach((offset, at) => {
      expect(body.slice(offset).startsWith(`${at + 1} 0 obj`)).toBe(true);
    });
  });
});
