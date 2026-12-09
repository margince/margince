import { expect, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { copy } from "./copy";
import { brandt, seededProject } from "./mockapi/fixtures";
import { company360 } from "./mockapi/records";
import { mockApi } from "./seed";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

// Removing a link has one look on the project page and the company page: a
// Remove glyph in view at rest on each row, named for the record it unlinks.
test.describe("AC-project-links: each link row's Remove", () => {
  const empty = { data: [], page: { next_cursor: null, has_more: false } };
  const removeFor = (name: string) =>
    copy(de["table.rowVerb"], { verb: de["rel.remove"], name });

  // Opens its confirm from the keyboard, meets AA, and Escape leaves the row
  // linked.
  async function walkRemove(
    page: import("@playwright/test").Page,
    name: string,
    label: string,
  ) {
    const trigger = page.getByRole("button", { name: removeFor(name) });
    await expect(trigger).toBeVisible();
    // The project's links stand in a drawer, so the confirm is one dialog more.
    const dialogs = page.getByRole("dialog");
    const under = await dialogs.count();
    await trigger.focus();
    await page.keyboard.press("Enter");
    await expect(dialogs).toHaveCount(under + 1);
    await settleAnimations(page);
    await expectNoAaViolations(page, label);
    await page.keyboard.press("Escape");
    await expect(dialogs).toHaveCount(under);
    await expect(trigger).toBeVisible();
  }

  test("on a project's companies and stakeholders", async ({ page }) => {
    await page.route(/\/v1\/projects\/pr-fleet\/360(\?.*)?$/, (route) =>
      route.fulfill({
        json: {
          as_of: "2026-07-06T09:00:00Z",
          project: {
            ...seededProject,
            companies: [
              {
                company_id: brandt.id,
                display_name: brandt.display_name,
                role: "customer",
              },
              {
                company_id: "o-relay",
                display_name: "Relay Systems",
                role: "partner",
              },
            ],
          },
          sections_omitted: [],
          phase_history: { data: [], phase_durations: [] },
          deals: empty,
          stakeholders: {
            data: [
              {
                relationship_id: "rel-1",
                contact_id: "p-anna",
                contact_name: "Anna Weber",
                role: "champion",
              },
            ],
            page: { next_cursor: null, has_more: false },
          },
          contracts: empty,
          documents: empty,
          commitments: empty,
          activities: empty,
        },
      }),
    );
    await page.goto("/#/projects/pr-fleet");
    await expect(
      page.getByRole("heading", { level: 1, name: seededProject.name }),
    ).toBeVisible();
    await page.getByRole("button", { name: de["record.moreActions"] }).click();
    await page
      .getByRole("button", { name: de["project.more.contacts"] })
      .click();
    await expect(
      page.getByRole("dialog", { name: de["project.more.contacts"] }),
    ).toBeVisible();
    await walkRemove(page, "Relay Systems", "project companies — confirm open");
    await walkRemove(page, "Anna Weber", "project stakeholders — confirm open");
  });

  test("on a company's projects, beside the key tag", async ({ page }) => {
    await page.route(/\/v1\/companies\/o-brandt\/360(\?.*)?$/, (route) =>
      route.fulfill({
        json: {
          ...company360,
          projects: [
            {
              project_id: seededProject.id,
              name: seededProject.name,
              key: seededProject.key,
              phase: "initiative",
              quiet: false,
            },
          ],
          projects_page: { has_more: false, next_cursor: null },
        },
      }),
    );
    await page.goto("/#/companies/o-brandt/deals");
    const row = page.locator(".pl-row", { hasText: seededProject.name });
    await expect(row.getByTitle(`[${seededProject.key}]`)).toHaveText(
      seededProject.key ?? "",
    );
    await walkRemove(
      page,
      seededProject.name,
      "company projects — confirm open",
    );
  });
});
