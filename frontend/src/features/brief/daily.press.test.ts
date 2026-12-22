// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { browserZone } from "../../format/timezone";
import {
  type PluralTranslator,
  type Translator,
  translate,
  translatePlural,
} from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { itemTitle } from "../../lib/worklistcopy";
import { meetingRow } from "../../testing/brief.fixtures";
import { dailyDay } from "../../testing/daily.fixtures";
import { dealRow, homeDeals, leadRow } from "../../testing/home.fixtures";
import {
  pressDone,
  pressLongDay,
  pressPayments,
} from "../../testing/press.fixtures";
import { dailyFront } from "./daily.model";
import { conciseDealName } from "./daily.pipeline";
import { pressEdition } from "./daily.press.edition";
import { feedMs } from "./daily.press.feed";
import { pdfOf } from "./daily.press.pdf";
import { drawEdition } from "./daily.press.sheet";
import type { PressReads } from "./daily.press.words";
import { buildQueue } from "./home.queue";

const t: Translator = (key, params) => translate("en", key, params);
const plural: PluralTranslator = (key, count, params) =>
  translatePlural("en", key, count, params);

const NOW = Date.parse(dailyDay.as_of);
const none: PressReads = {
  range: { meetings: [], cutAt: undefined, diary: "connected", stale: false },
  done: undefined,
  payments: undefined,
};
/** Everything Home reads beside its main answer, each with something in it. */
const full: PressReads = {
  range: {
    meetings: [
      {
        id: "next-day",
        at: new Date(NOW + 24 * 3_600_000).toISOString(),
        precision: "instant",
        title: "Site visit tomorrow",
        minutes: 30,
      },
    ],
    cutAt: undefined,
    diary: "connected",
    stale: false,
  },
  done: { data: pressDone, stale: false },
  payments: { summary: pressPayments, failed: false },
};

const editionOf = (
  data: HomeDeals,
  { stale = false, reads = none, now = 0 } = {},
) => {
  const zone = browserZone();
  const queue = buildQueue(data, now, "en", zone);
  return pressEdition(
    data,
    dailyFront(data, queue, stale),
    reads,
    { work: queue.length, stale },
    {
      t,
      plural,
      locale: "en",
      zone,
      companyZone: zone,
      viewer: undefined,
      operator: false,
      now,
      date: "Monday, 31 August 2026",
      edition: "Your edition",
    },
  );
};

const columnOf = (edition: ReturnType<typeof editionOf>, section: string) =>
  edition.front.columns.find((column) => column.section === section);

const titles = (edition: ReturnType<typeof editionOf>, key: string) =>
  edition.sections
    .find((section) => section.key === key)
    ?.groups.flatMap((group) => group.stories.map((story) => story.title));

describe("pressEdition", () => {
  it("prints every section Home shows, in Home's order", () => {
    const edition = editionOf(pressLongDay, { reads: full, now: NOW });
    expect(edition.sections.map((section) => section.key)).toEqual([
      "meetings",
      "next",
      "deals",
      "done",
      "moved",
      "payments",
      "leads",
      "other",
    ]);
    expect(edition.front.days.some((day) => day.today)).toBe(true);
    expect(edition.front.milestone?.name).toBeTruthy();
  });

  it("prints every row of a list, however long", () => {
    const edition = editionOf(pressLongDay, { reads: full, now: NOW });
    expect(titles(edition, "deals")).toHaveLength(pressLongDay.deals.length);
    expect(titles(edition, "deals")).toEqual(
      expect.arrayContaining(
        pressLongDay.deals.map((row) => conciseDealName(row.name)),
      ),
    );
    expect(titles(edition, "leads")).toEqual(
      expect.arrayContaining(pressLongDay.leads.rows.map((row) => row.name)),
    );
    expect(titles(edition, "other")).toHaveLength(
      pressLongDay.other_work.length,
    );
    const receipts = pressDone.deals.flatMap((deal) => deal.receipts);
    expect(titles(edition, "done")).toHaveLength(
      receipts.length + (pressDone.other_deal_changes?.length ?? 0),
    );
    expect(titles(edition, "payments")).toEqual(
      expect.arrayContaining(
        pressPayments.customers.map((customer) => customer.company_name),
      ),
    );
    expect(titles(edition, "meetings")).toEqual(
      expect.arrayContaining([
        "Site visit tomorrow",
        ...pressLongDay.meetings.map((item) => itemTitle(item, t, "en")),
      ]),
    );
  });

  it("lists a meeting of today once when the calendar holds it too", () => {
    const today = meetingRow("m1", true, new Date(NOW).toISOString());
    const edition = editionOf(homeDeals([], [], { meetings: [today] }), {
      now: NOW,
      reads: {
        ...none,
        range: {
          meetings: [
            {
              id: "m1",
              at: new Date(NOW).toISOString(),
              precision: "instant",
              title: "The same meeting",
              minutes: 30,
            },
          ],
          cutAt: undefined,
          diary: "connected",
          stale: false,
        },
      },
    });
    expect(titles(edition, "meetings")).toHaveLength(1);
  });

  it("says a read that failed was not read, and leaves out an empty section", () => {
    const edition = editionOf(homeDeals(), {
      reads: {
        range: "failed",
        done: { data: undefined, stale: false },
        payments: { summary: pressPayments, failed: true },
      },
      now: NOW,
    });
    const foot = (key: string) =>
      edition.sections.find((section) => section.key === key)?.foot;
    expect(foot("done")).toEqual([t("daily.press.unread")]);
    expect(foot("payments")).toEqual([t("daily.press.unread")]);
    expect(titles(edition, "payments")).toEqual([]);
    expect(foot("meetings")).toEqual([t("daily.week.unread")]);
    expect(foot("deals")).toBeUndefined();
    expect(foot("other")).toBeUndefined();
  });

  it("says payments still loading when the press ran were not read", () => {
    const edition = editionOf(homeDeals(), {
      reads: { ...none, payments: "unread" },
    });
    expect(
      edition.sections.find((section) => section.key === "payments")?.foot,
    ).toEqual([t("daily.press.unread")]);
  });

  it("prints a masked amount as nothing at all", () => {
    const edition = editionOf(
      homeDeals([
        dealRow("open", "waiting"),
        dealRow("hidden", "waiting", { amount_masked: true }),
      ]),
    );
    const deals = columnOf(edition, "deals")?.rows ?? [];
    expect(deals.find(([name]) => name === "Deal open")?.[1]).toContain("€");
    expect(deals.find(([name]) => name === "Deal hidden")?.[1]).not.toMatch(
      /€|\d/,
    );
    const story = edition.sections
      .find((section) => section.key === "deals")
      ?.groups.flatMap((group) => group.stories)
      .find((row) => row.title === "Deal hidden");
    expect(story).toBeDefined();
    expect(story?.aside).toBeUndefined();
  });

  it("distinguishes leads with nothing due from a failed read", () => {
    const day = homeDeals([], [], {
      leads: { rows: [], folded: { count: 12 }, dormant_count: 45 },
    });
    expect(columnOf(editionOf(day), "leads")?.rows).toEqual([
      ["12 leads, nothing due", ""],
      ["45 dormant leads", ""],
    ]);
    const failed = columnOf(
      editionOf({
        ...day,
        sections: { ...day.sections, leads: { state: "failed" } },
      }),
      "leads",
    );
    expect(failed?.empty).toBe(t("daily.press.unread"));
    expect(failed?.rows).toEqual([]);
  });

  it("prints open leads with nothing due in Home's order, with the scores the reader may see", () => {
    const open = (id: string, name: string, extra = {}) => ({
      ...leadRow(id, {
        name,
        company: `${name} Ltd`,
        score: 61,
        score_reason: "decision_maker_title",
      }),
      ...extra,
    });
    const entries = [
      open("l1", "First"),
      open("l2", "Second", { assessment_reason: "Asked for a quote." }),
      open("l3", "Third", { score_hidden: true }),
      open("l4", "Fourth"),
    ];
    const edition = editionOf(
      homeDeals([], [], {
        leads: {
          rows: [],
          prospects: [entries[1]],
          folded: { count: 4, entries },
          dormant_count: 2,
        },
      }),
    );
    expect(columnOf(edition, "leads")?.rows).toEqual([
      ["First", "First Ltd"],
      ["Second", "Second Ltd"],
      ["Third", "Third Ltd"],
    ]);
    expect(titles(edition, "leads")).toEqual([
      "First",
      "Second",
      "Third",
      "Fourth",
    ]);
    const section = edition.sections.find(({ key }) => key === "leads");
    const facts = section?.groups.flatMap((group) =>
      group.stories.map((story) => story.facts?.join()),
    );
    const score = /Potential 61\/100 · .*Decision-maker title/;
    expect(facts?.[0]).toMatch(score);
    expect(facts?.[1]).toMatch(score);
    expect(facts?.[1]).toContain(t("daily.leads.revisit"));
    expect(facts?.[2]).not.toMatch(/Potential|61|Decision-maker/);
    expect(section?.foot).toContain("6 open leads on Home · 2 dormant leads");
  });

  it("prints a failed refresh of a quiet review as unread, not quiet", () => {
    const quiet = homeDeals([], [], {
      review: { coverage: "complete", decisions: [] },
    });
    const edition = editionOf(quiet, { stale: true });
    expect(edition.front.headline).toBe(t("home.sentence.unread"));
    expect(columnOf(edition, "next")?.empty).toBe(t("home.sentence.unread"));
  });

  it("leads with the clear day and says so when nothing is planned", () => {
    const edition = editionOf(
      homeDeals([], [], { review: { coverage: "complete", decisions: [] } }),
    );
    expect(edition.front.headline).toBe(t("daily.clear.title"));
    expect(edition.front.feature.title).toBe(t("daily.week.none"));
    expect(edition.front.columns.map((column) => column.rows.length)).toEqual([
      0, 0, 0, 0,
    ]);
    expect(edition.sections).toEqual([]);
  });
});

/** Stands in for a path, which happy-dom has none of; the press only fills it. */
class NoPath {
  arc() {}
  roundRect() {}
}

/**
 * The words the press draws, page by page. happy-dom has no canvas, so a
 * context that records each fillText stands in at that boundary; every glyph
 * is five points wide.
 */
function drawnPages(
  data: HomeDeals,
  options?: Parameters<typeof editionOf>[1],
): string[][] {
  const pages = new Map<HTMLCanvasElement, string[]>();
  const nothing = () => undefined;
  vi.stubGlobal("Path2D", NoPath);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(
    function (this: HTMLCanvasElement) {
      const said = pages.get(this) ?? [];
      pages.set(this, said);
      const context = {
        scale: nothing,
        translate: nothing,
        rotate: nothing,
        save: nothing,
        restore: nothing,
        fill: nothing,
        stroke: nothing,
        fillRect: nothing,
        measureText: (words: string) => ({ width: words.length * 5 }),
        fillText: (words: string) => {
          said.push(words);
        },
      };
      return context as unknown as CanvasRenderingContext2D;
    },
  );
  const ink = "#000";
  drawEdition(
    editionOf(data, options),
    {
      ink,
      muted: ink,
      green: ink,
      rule: ink,
      paper: ink,
      tint: ink,
      band: ink,
    },
    { serif: "serif", sans: "sans-serif" },
  );
  return [...pages.values()];
}

const drawnWords = (data: HomeDeals) => drawnPages(data).flat().join(" | ");

describe("what the press draws", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("draws every word of the inner pages and never cuts one short", () => {
    const pages = drawnPages(pressLongDay, { reads: full, now: NOW });
    expect(pages.length).toBeGreaterThan(3);
    const drawn = pages.slice(1).flat();
    expect(drawn.filter((words) => words.endsWith("…"))).toEqual([]);
    const text = drawn.join(" ");
    const { sections } = editionOf(pressLongDay, { reads: full, now: NOW });
    for (const section of sections)
      for (const story of section.groups.flatMap((group) => group.stories))
        for (const word of [story.title, story.text, story.quote]
          .join(" ")
          .split(/\s+/))
          expect(text).toContain(word);
  });

  it("names the page each front column goes on at", () => {
    const pages = drawnPages(pressLongDay, { reads: full, now: NOW });
    const leads = pages.findIndex(
      (said, at) => at > 0 && said.includes(t("daily.page.leads")),
    );
    expect(pages[0]).toContain(
      t("daily.press.turn", { page: String(leads + 1) }),
    );
    expect(pages.flat()).toContain(
      t("daily.press.continued", { title: t("daily.page.deals") }),
    );
  });
  const failed = { state: "failed" as const, failed_sources: ["calendar"] };

  it("never prints an unread calendar as a free day", () => {
    const empty = homeDeals();
    const drawn = drawnWords({
      ...empty,
      sections: { ...empty.sections, meetings: failed },
    });
    expect(drawn).toContain(t("daily.press.unread"));
    expect(drawn).not.toContain(t("daily.week.none"));
    expect(drawn).not.toContain(t("daily.priority.quiet"));
    expect(drawn).not.toContain(t("daily.clear.title"));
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

describe("feedMs", () => {
  it("gives every page its time, and stops growing at a pile's height", () => {
    expect(feedMs(3)).toBeGreaterThan(feedMs(1));
    expect(feedMs(60)).toBe(feedMs(40));
    expect(feedMs(60)).toBeLessThan(9_000);
  });
});

describe("pdfOf", () => {
  // A canvas stands in for the drawn page: jsdom draws nothing, and the PDF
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
