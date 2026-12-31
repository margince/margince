// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { meFixture } from "../src/testing/mefixture";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { brandt, E2E_ADMIN_GRANTS } from "./mockapi/fixtures";
import { page as listPage } from "./mockapi/server";
import { expectShellRendered } from "./screens";
import { mockApi, servePrincipal } from "./seed";
import { pageOverflow } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
  // The shared admin only reads companies, and this tab's verbs need the write.
  await servePrincipal(
    page,
    meFixture({ allow: { ...E2E_ADMIN_GRANTS, company: ["read", "update"] } }),
  );
});

function profileRow(field: string, value: string) {
  return {
    id: `pf-${field}`,
    field,
    value,
    source: "site_read",
    captured_by: "agent:site-read",
    version: 1,
    updated_at: "2026-06-01T00:00:00Z",
  };
}

async function openProfileTab(
  page: Page,
  fields: readonly ReturnType<typeof profileRow>[] = [],
) {
  await page.route(`**/v1/companies/${brandt.id}/profile-fields`, (route) =>
    route.fulfill({ json: { data: fields } }),
  );
  // Nobody has read the website yet; the harness would answer a list page.
  await page.route(`**/v1/companies/${brandt.id}/site-reads/latest`, (route) =>
    route.fulfill({ status: 204 }),
  );
  await page.goto(`/#/companies/${brandt.id}/profile`);
  await page.waitForLoadState("networkidle");
  await expectShellRendered(page);
}

function factRow(field: string, value: string, confidence = 0.9) {
  const key = value.toLowerCase().replaceAll(" ", "-");
  return {
    id: `f-${key}`,
    category: "offering",
    field,
    value,
    value_key: key,
    source: "site_read",
    captured_by: "agent:deepread",
    evidence_snippet: `Unser Angebot umfasst auch ${value}.`,
    source_url: "https://brandt.example/leistungen",
    confidence,
    retrieved_at: "2026-06-01T00:00:00Z",
    verified_at: null as string | null,
    version: 3,
    updated_at: "2026-06-01T00:00:00Z",
  };
}

// Answers the facts from a list that remembers each confirm, and logs the writes.
async function serveFacts(
  page: Page,
  seed: readonly ReturnType<typeof factRow>[],
) {
  let held = [...seed];
  const writes: string[] = [];
  const facts = `/v1/companies/${brandt.id}/facts`;
  await page.route(`**${facts}`, (route) =>
    route.fulfill({ json: { data: held } }),
  );
  await page.route(`**${facts}/*/confirm`, async (route) => {
    const request = route.request();
    const path = decodeURIComponent(new URL(request.url()).pathname);
    writes.push(
      `${request.method()} ${path.slice(facts.length)} @${request.headers()["if-match"]}`,
    );
    const confirmed = held.find((fact) =>
      path.endsWith(`/${fact.field}:${fact.value_key}/confirm`),
    );
    held = held.map((fact) =>
      fact === confirmed
        ? { ...fact, verified_at: "2026-06-02T00:00:00Z", version: 4 }
        : fact,
    );
    await route.fulfill({ json: confirmed });
  });
  return writes;
}

test.describe("at 390px", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("AC-company-relationships: a company's relationship table folds at 390 and keeps each date whole", async ({
    page,
  }) => {
    await page.route(/\/v1\/relationships(\?.*)?$/, (route) =>
      route.fulfill({
        json: listPage([
          {
            id: "r-anna",
            kind: "employment",
            company_id: brandt.id,
            contact_id: "p-anna",
            role: "Leiterin Einkauf und strategische Beschaffung",
            started_at: "2021-03-01",
            ended_at: "2024-11-30",
            is_current_primary: false,
            employment_status: "former",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-06-01T00:00:00Z",
          },
        ]),
      }),
    );
    await openProfileTab(page);
    const dates = page
      .getByRole("region", { name: de["co.chapter.connections"] })
      .locator(".relationshiprows-date");
    await expect(dates).toHaveCount(2);
    await settleAnimations(page);
    expect(await pageOverflow(page)).toEqual([]);
    const pastScrollBox = await page.evaluate(() =>
      Array.from(document.querySelectorAll(".table-scroll")).flatMap((box) =>
        Array.from(box.querySelectorAll("td, th"))
          .filter(
            (cell) =>
              cell.getBoundingClientRect().right >
              box.getBoundingClientRect().right + 1,
          )
          .map((cell) => (cell.textContent ?? "").trim()),
      ),
    );
    expect(pastScrollBox).toEqual([]);
    const lineBoxes = await dates.evaluateAll((nodes) =>
      nodes.map(
        (node) =>
          new Set(
            Array.from(node.getClientRects(), (rect) => Math.round(rect.top)),
          ).size,
      ),
    );
    expect(lineBoxes).toEqual([1, 1]);
    await expectNoAaViolations(page, "company profile, relationships (390px)");
  });

  test("AC-company-profile: each jump chip at 390 takes focus to the chapter it names", async ({
    page,
  }) => {
    await openProfileTab(page);
    const chips = page.getByRole("navigation", {
      name: de["contact.chapter.jump"],
    });
    for (const title of [
      de["contact.chapter.recordKeeping"],
      de["co.chapter.connections"],
      de["co.chapter.facts"],
      de["co.chapter.profile"],
    ]) {
      // A chip's name is its chapter's title, then the reading.
      await chips
        .getByRole("button", { name: new RegExp(`^${title}`) })
        .click();
      const chapter = page.getByRole("region", { name: title, exact: true });
      await expect(chapter).toBeFocused();
      await expect(chapter.getByRole("heading", { level: 2 })).toBeInViewport();
    }
    expect(await pageOverflow(page)).toEqual([]);
  });

  test("AC-company-profile: the Profile chapter reads in one column at 390 and adds a missing field", async ({
    page,
  }) => {
    await openProfileTab(page, [
      profileRow(
        "offer_summary",
        "Ladeinfrastrukturplanung und Betriebsführung für Elektroflotten, von der Standortprüfung bis zum Wartungsvertrag.",
      ),
      profileRow("icp", "Speditionen mit 50 bis 500 Fahrzeugen."),
    ]);
    const chapter = page.getByRole("region", {
      name: de["co.chapter.profile"],
      exact: true,
    });
    const sells = await chapter
      .getByRole("heading", { name: de["co.profile.sells"] })
      .boundingBox();
    const buys = await chapter
      .getByRole("heading", { name: de["co.profile.buys"] })
      .boundingBox();
    expect(buys?.x).toBe(sells?.x);
    expect(buys?.y ?? 0).toBeGreaterThan(sells?.y ?? 0);
    expect(await pageOverflow(page)).toEqual([]);
    await settleAnimations(page);
    await expectNoAaViolations(page, "company profile, chapters (390px)");

    // The edit press below the mark must leave it the whole target to tap.
    const tappable = await chapter
      .locator("#co-narrative-offer_summary .evmark-trigger")
      .evaluate((mark) => {
        const { left, top, width, height } = mark.getBoundingClientRect();
        return Array.from({ length: Math.round(height) }, (_, line) =>
          document.elementFromPoint(left + width / 2, top + line),
        ).filter((hit) => hit === mark).length;
      });
    expect(tappable).toBeGreaterThanOrEqual(24);

    const field = de["co.profileField.sales_motion"];
    await chapter
      .getByRole("button", {
        name: de["co.profile.addField"].replace("{field}", field),
      })
      .click();
    await expect(
      page.getByRole("dialog", { name: field }).getByRole("textbox"),
    ).toBeFocused();
    expect(await pageOverflow(page)).toEqual([]);
  });
});

test.describe("the facts", () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  const SURE = factRow("product", "Spannsysteme");
  const FIRST = factRow("service", "Maschinenumbau", 0.2);
  const SECOND = factRow("service", "Ersatzteildienst", 0.2);
  const LEFT = factRow("service", "Kalibrierung", 0.2);
  const UNSURE = [FIRST, SECOND, LEFT];
  const chapterOf = (page: Page) =>
    page.getByRole("region", { name: de["co.chapter.facts"], exact: true });

  test("AC-company-profile: a fact's chip opens its receipt, and Escape returns to the chip", async ({
    page,
  }) => {
    await serveFacts(page, [SURE]);
    await openProfileTab(page);
    const chip = chapterOf(page).getByRole("button", {
      name: SURE.value,
      exact: true,
    });
    await chip.click();
    const receipt = page.getByRole("dialog");
    await expect(receipt.getByText(SURE.evidence_snippet)).toBeVisible();
    await settleAnimations(page);
    await expectNoAaViolations(page, "company profile, a fact's receipt");
    await page.keyboard.press("Escape");
    await expect(receipt).toHaveCount(0);
    await expect(chip).toBeFocused();
  });

  test("AC-company-profile: two ticked facts are confirmed at once, and the count to check goes down", async ({
    page,
  }) => {
    const writes = await serveFacts(page, [SURE, ...UNSURE]);
    await openProfileTab(page);
    const chapter = chapterOf(page);
    const toCheck = (count: number) =>
      chapter.getByRole("button", {
        name: new RegExp(`^${de["contact.chapter.toCheck"]}\\s*${count}$`),
      });
    await toCheck(3).click();
    const rows = chapter
      .getByRole("list", { name: de["co.facts.checkList"] })
      .getByRole("listitem");
    await expect(rows).toHaveCount(3);
    for (const fact of [FIRST, SECOND]) {
      await chapter
        .getByRole("checkbox", {
          name: de["bulk.selectRow"].replace("{name}", fact.value),
        })
        .check();
    }
    await chapter
      .getByRole("button", {
        name: de["co.facts.confirmCount_other"].replace("{count}", "2"),
        exact: true,
      })
      .click();

    await expect(toCheck(1)).toBeVisible();
    await expect(rows).toHaveCount(1);
    await expect(rows.getByText(LEFT.value, { exact: true })).toBeVisible();
    expect([...writes].sort()).toEqual(
      [FIRST, SECOND]
        .map((fact) => `POST /${fact.field}:${fact.value_key}/confirm @3`)
        .sort(),
    );
  });

  test("AC-company-profile: the search narrows the facts and clears again", async ({
    page,
  }) => {
    await serveFacts(page, [SURE, ...UNSURE]);
    await openProfileTab(page);
    const chapter = chapterOf(page);
    const search = chapter.getByRole("searchbox", {
      name: de["co.facts.search"],
    });
    const drawn = (value: string) =>
      chapter.locator("[data-fact]", { hasText: value });
    await search.fill("spann");
    await expect(drawn(SURE.value)).toBeVisible();
    await expect(drawn(FIRST.value)).toHaveCount(0);

    await search.fill("zzz");
    await expect(drawn(SURE.value)).toHaveCount(0);
    await chapter
      .getByRole("button", { name: de["table.clearSearch"] })
      .click();
    await expect(search).toBeFocused();
    await expect(search).toHaveValue("");
    await expect(drawn(SURE.value)).toBeVisible();
    await expect(drawn(FIRST.value)).toBeVisible();
  });
});
