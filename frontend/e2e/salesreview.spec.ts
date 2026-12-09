import { expect, type Locator, type Page, test } from "@playwright/test";
import { quarterSales } from "../src/features/analytics/analytics.overview.scenariodata";
import { de } from "../src/i18n/de";
import { meFixture } from "../src/testing/mefixture";
import { reportingStoryCatalog } from "../src/testing/reporting.fixtures";
import { mockApi, servePrincipal } from "./seed";

// Compact readings precede a substantial outlook on desktop and phone.
const VIEWPORT = { width: 1366, height: 768 };

// A quarter with a target it is short of, built from the story evaluation.
const QUARTER = quarterSales();

const finding = (id: string, type: string, deal: string, label: string) => ({
  id,
  type,
  subject_kind: "deal",
  subject_id: deal,
  subject: { type: "deal", id: deal, label },
  severity: "high",
  affected_minor: 4_800_000,
  currency: "EUR",
  status: "open",
  first_seen_at: "2026-10-12T02:00:00Z",
  last_seen_at: "2026-10-31T02:00:00Z",
  inputs_changed: false,
  destination: { screen: "forecast_review", mode: "answer" },
});

// Three findings on two deals, as listInputChecks answers them.
const CHECKS = {
  data: [
    finding("f-1", "close_past", "d-1", "Harbourline depot retrofit"),
    finding("f-2", "no_next_step", "d-1", "Harbourline depot retrofit"),
    finding("f-3", "close_past", "d-2", "Quayside fleet tools"),
  ],
  groups: [
    {
      type: "close_past",
      findings: 2,
      deals: 2,
      other_findings: 0,
      exposure: [{ currency: "EUR", amount_minor: 9_600_000 }],
      destination: { screen: "forecast_review", mode: "answer" },
    },
    {
      type: "no_next_step",
      findings: 1,
      deals: 1,
      other_findings: 0,
      exposure: [{ currency: "EUR", amount_minor: 4_800_000 }],
      destination: { screen: "forecast_review", mode: "answer" },
    },
  ],
  totals: { findings: 3, deals: 2, other_findings: 0 },
};

async function openSalesReview(page: Page, evaluation: unknown = QUARTER) {
  await page.setViewportSize(VIEWPORT);
  await mockApi(page);
  // The mock's admin holds no forecast grant, so the checks would be withheld.
  await servePrincipal(
    page,
    meFixture({
      rowScope: "all",
      allow: {
        deal: ["read"],
        forecast: ["read"],
        pipeline: ["read"],
        report_definition: ["read", "create"],
        reporting_framework: ["read"],
        installation_settings: ["read"],
      },
    }),
  );
  await page.route("**/v1/analytics/metrics", (route) =>
    route.fulfill({
      json: {
        ...reportingStoryCatalog,
        assessment_views: ["sales", "prospecting", "team"],
      },
    }),
  );
  await page.route("**/v1/analytics/assessment", (route) =>
    route.fulfill({
      json: {
        evaluation_key: QUARTER.evaluation_key,
        generated_at: "2026-11-03T09:00:00Z",
        generated_by: "model",
        sentences: [
          {
            text: "Review confirmed commitments with their owners before changing the forecast.",
            kind: "observation",
            cells: ["metric:bookings_won"],
          },
        ],
        paragraphs: [
          [
            {
              text: "Review confirmed commitments with their owners before changing the forecast.",
              kind: "observation",
              cells: ["metric:bookings_won"],
            },
          ],
          [
            {
              text: "Open pipeline shows the opportunities available, while close dates determine which belong to this quarter. Review those opportunities alongside the target before deciding the next forecast call.",
              kind: "observation",
              cells: ["metric:bookings_won"],
            },
          ],
        ],
        cells: [
          {
            id: "metric:bookings_won",
            label: "Sales won",
            value: "420000 EUR",
            display: "420.000 EUR",
          },
        ],
        decisions: 0,
      },
    }),
  );
  await page.route(/\/v1\/analytics\/evaluate/, (route) =>
    route.fulfill({ json: evaluation }),
  );
  await page.route(/\/v1\/forecast\/assurance\/exceptions/, (route) =>
    route.fulfill({ json: CHECKS }),
  );
  await page.goto("/#/analytics/overview?overview=sales", {
    waitUntil: "networkidle",
  });
}

// The element lies wholly inside the viewport: below nothing, cut by no edge.
async function inFirstScreen(what: string, element: Locator) {
  await expect(element, what).toBeVisible();
  const box = await element.boundingBox();
  expect(box, `${what} has a box`).not.toBeNull();
  if (!box) return;
  expect(box.x, `${what} starts inside the left edge`).toBeGreaterThanOrEqual(
    0,
  );
  expect(
    box.x + box.width,
    `${what} ends inside the right edge`,
  ).toBeLessThanOrEqual(VIEWPORT.width);
  expect(box.y, `${what} starts below the top`).toBeGreaterThanOrEqual(0);
  expect(box.y + box.height, `${what} ends above the fold`).toBeLessThanOrEqual(
    VIEWPORT.height,
  );
}

test("sales won and three quarter readings precede a readable outlook at 1366×768", async ({
  page,
}, testInfo) => {
  await openSalesReview(page);
  const lead = page.getByRole("region", {
    name: de["analytics.overview.readings"],
  });
  await inFirstScreen("sales won", lead.locator(".analytics-lead-figure"));
  const readings = lead.locator("section.stat-card");
  await expect(readings).toHaveCount(3);
  for (let at = 0; at < 3; at++)
    await inFirstScreen(`reading ${at + 1}`, readings.nth(at));
  const outlook = page.getByRole("region", {
    name: de["analytics.outlook.sales"],
  });
  await inFirstScreen(
    "outlook heading",
    outlook.getByRole("heading", { name: de["analytics.outlook.sales"] }),
  );
  await expect(outlook.locator(".analytics-outlook-prose p")).toHaveCount(2);
  await expect(
    page.getByRole("region", { name: "Zusammenfassung" }),
  ).toHaveCount(0);
  await expect(page.getByText("Observation", { exact: true })).toHaveCount(0);
  await page.screenshot({
    path: testInfo.outputPath("sales-review-desktop.png"),
    fullPage: true,
  });
  // Nothing pushes the page sideways, neither the document nor the column
  // that scrolls the content.
  const overflow = await page.evaluate(() => {
    const wider = (node: Element) => node.scrollWidth > node.clientWidth;
    const column = document.querySelector("main");
    return {
      document: wider(document.documentElement),
      column: column ? wider(column) : false,
    };
  });
  expect(overflow).toEqual({ document: false, column: false });
});

test("the complete outlook stays readable on a phone with keyboard evidence access", async ({
  page,
}) => {
  await openSalesReview(page);
  await page.setViewportSize({ width: 390, height: 844 });
  const outlook = page.getByRole("region", {
    name: de["analytics.outlook.sales"],
  });
  await expect(outlook.locator(".analytics-outlook-prose p")).toHaveCount(2);
  const records = outlook.getByRole("button", {
    name: de["analytics.outlook.records"],
  });
  await records.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(records).toBeFocused();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});

const WIDE = { width: 1440, height: 900 };

test("the lead's door opens the records behind sales won at 1440×900", async ({
  page,
}) => {
  await openSalesReview(page);
  await page.route(/\/v1\/analytics\/evidence/, (route) =>
    route.fulfill({
      json: {
        context: QUARTER.context,
        metric: "bookings_won",
        truncated: false,
        rows: [
          {
            key: "d-1",
            label: "Harbourline depot retrofit",
            value: 42_000_000,
            restricted: false,
          },
        ],
      },
    }),
  );
  await page.setViewportSize(WIDE);
  await page
    .getByRole("region", { name: de["analytics.overview.readings"] })
    .locator(".analytics-lead-aside")
    .getByRole("button", { name: de["reporting.viewRecords"], exact: true })
    .click();
  await expect(
    page.getByRole("dialog").getByText("Harbourline depot retrofit"),
  ).toBeVisible();
});

test("every stage bar starts and ends at one x whatever its amount at 1440×900", async ({
  page,
}) => {
  // One stage far smaller than the others, so its amount is the narrowest.
  const uneven = {
    ...QUARTER,
    charts: QUARTER.charts.map((chart) =>
      chart.kind === "stage_distribution"
        ? {
            ...chart,
            points: chart.points.map((point, at) =>
              at === 0 ? { ...point, value: 90_000 } : point,
            ),
          }
        : chart,
    ),
  };
  await openSalesReview(page, uneven);
  await page.setViewportSize(WIDE);
  // The stage chart is a tab of the tray over the review's one chart.
  await page
    .getByRole("region", { name: de["analytics.overview.chartTabs"] })
    .locator("section.stat-card", {
      hasText: de["reporting.stage_distribution"],
    })
    .getByRole("button", { name: de["stat.chart"], exact: true })
    .click();
  const rows = page.locator(".barlist-row");
  await expect(rows).toHaveCount(3);
  const tracks = await rows.evaluateAll((elements) =>
    elements.map((row) => {
      const amount = row.querySelector(".barlist-amount");
      const track = row.querySelector(".meterbar");
      if (!amount || !track)
        throw new Error(`bar row ${row.textContent} lacks its amount or track`);
      const ink = document.createRange();
      ink.selectNodeContents(amount);
      const bar = track.getBoundingClientRect();
      return {
        amount: Math.round(ink.getBoundingClientRect().width),
        x: Math.round(bar.x),
        width: Math.round(bar.width),
      };
    }),
  );
  expect(new Set(tracks.map((track) => track.amount)).size).toBeGreaterThan(1);
  for (const track of tracks.slice(1)) {
    expect(track.x).toBe(tracks[0].x);
    expect(track.width).toBe(tracks[0].width);
  }
});
