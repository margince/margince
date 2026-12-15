import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { copy } from "./copy";
import { mockApi } from "./seed";

/**
 * A record the CSV importer created says so on its page. The administrator who
 * ran the import holds captured_by on every such row, so without the import
 * reading the page would tell them they typed it. Read on the real page, where
 * the details, the member lookup and the popover have to agree.
 *
 * "Added by" stands under the details column's "More details", and its value
 * opens the upload's name.
 */

const BY_IMPORT = copy(de["trust.addedByYouImported"]);
const UPLOAD = copy(de["trust.addedByFromImport"], {
  name: "pipedrive-export",
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

for (const [record, route] of [
  ["company", "/#/companies/o-imported"],
  ["contact", "/#/contacts/p-imported"],
] as const) {
  test(`an imported ${record} says it came by import and names its upload`, async ({
    page,
  }) => {
    await page.goto(route);
    const details = page.locator(".record-split-details");
    await details.getByText(de["record.details.more"], { exact: true }).click();

    const addedBy = details.getByRole("button", { name: BY_IMPORT });
    await expect(addedBy).toBeVisible();
    await addedBy.click();
    await expect(page.getByText(UPLOAD)).toBeVisible();
    await expect(page.getByText(/mirror:/)).toHaveCount(0);
  });
}
