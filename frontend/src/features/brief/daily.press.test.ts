// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { browserZone } from "../../format/timezone";
import {
  type PluralTranslator,
  type Translator,
  translate,
  translatePlural,
} from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { dailyFront } from "./daily.model";
import { pressEdition } from "./daily.press.edition";
import { pdfOf } from "./daily.press.pdf";
import { buildQueue } from "./home.queue";

const t: Translator = (key, params) => translate("en", key, params);
const plural: PluralTranslator = (key, count, params) =>
  translatePlural("en", key, count, params);

const editionOf = (data: HomeDeals) =>
  pressEdition(
    data,
    dailyFront(data, buildQueue(data, 0, "en", browserZone())),
    {
      t,
      plural,
      locale: "en",
      zone: browserZone(),
      now: 0,
      date: "Monday, 31 August 2026",
      edition: "Your edition",
    },
  );

describe("pressEdition", () => {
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
      ["12 more leads, nothing due", ""],
      ["45 dormant leads", ""],
    ]);
    const failed = editionOf({
      ...day,
      sections: { ...day.sections, leads: { state: "failed" } },
    });
    expect(failed.columns[3]?.empty).toBe(t("state.partial"));
    expect(failed.columns[3]?.rows).toEqual([]);
  });

  it("leads with the quiet line and says so when nothing is planned", () => {
    const edition = editionOf(homeDeals());
    expect(edition.headline).toBe(t("daily.priority.quiet"));
    expect(edition.feature.title).toBe(t("daily.week.none"));
    expect(edition.columns.map((column) => column.rows.length)).toEqual([
      0, 0, 0, 0,
    ]);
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
