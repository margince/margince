// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, test } from "@playwright/test";
import { runningDataTask } from "../src/features/settings/datataskshealth.fixtures";
import { healthReport } from "../src/features/settings/systemhealth.fixtures";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { meFixture } from "../src/testing/mefixture";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { mockApi, servePrincipal } from "./seed";
import { pageOverflow } from "./waits";

test.skip(!!process.env.BASE_URL, "reads mock fixtures");
test.use({ viewport: { width: 390, height: 844 } });

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test("an example note is added from the keyboard and nothing is saved", async ({
  page,
}) => {
  const writes: string[] = [];
  await page.route("**/v1/me/ai-task-instructions/*", (route) => {
    const request = route.request();
    if (request.method() !== "GET") writes.push(request.method());
    return route.fulfill({
      json: {
        task: new URL(request.url()).pathname.split("/").at(-1),
        instruction: "",
        count_as_business: [],
        count_as_not_business: [],
        configuration: "core",
        layers: ["core"],
        updated_at: null,
      },
    });
  });
  await page.goto("/#/settings/account");
  const examples = page.getByRole("group", {
    name: de["aiInstructions.examples"],
  });
  const adds = examples.getByRole("button");
  await expect(adds).toHaveCount(4);
  await adds.first().focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("textbox", { name: de["aiInstructions.textLabel"] }).first(),
  ).toHaveValue(de["aiInstructions.example.newsletters"]);
  await expect(adds.first()).toBeDisabled();
  await page.keyboard.press("Tab");
  await expect(adds.nth(1)).toBeFocused();
  expect(writes).toEqual([]);
  await expect(
    page.getByRole("heading", { name: de["aiInstructions.rewriteTitle"] }),
  ).toBeVisible();
  expect(await pageOverflow(page)).toEqual([]);
  await settleAnimations(page);
  await expectNoAaViolations(page, "settings/account example notes (390px)");
});

test("the reply and label reviews ask for a day before they preview", async ({
  page,
}) => {
  await servePrincipal(
    page,
    meFixture({
      allow: {
        job_health: ["read"],
        installation_settings: ["read"],
        data_task: ["read", "update"],
        activity: ["read", "update", "delete"],
      },
    }),
  );
  await page.route("**/v1/admin/system-health", (route) =>
    route.fulfill({ json: healthReport }),
  );
  await page.route("**/v1/admin/data-tasks", (route) =>
    route.fulfill({
      json: {
        data: [
          {
            ...runningDataTask,
            status: "paused",
            review_kind: "home_attention",
          },
        ],
      },
    }),
  );
  await page.goto(
    "/#/settings/system-health/diagnostics?section=dataTasks.title",
  );
  const preview = page.getByRole("button", {
    name: de["homeRepair.preview"],
  });
  for (const source of ["homeRepair.replies", "homeRepair.labels"] as const) {
    await page.getByRole("button", { name: de[source] }).click();
    await expect(preview).toBeDisabled();
    const since = page.getByRole("textbox", {
      name: de["homeRepair.mailSince"],
    });
    await since.fill("2026-05-01");
    await since.press("Enter");
    await expect(preview).toBeEnabled();
    expect(await pageOverflow(page)).toEqual([]);
    await since.fill("");
    await since.press("Enter");
  }
  await settleAnimations(page);
  await expectNoAaViolations(page, "reviewed re-run sources (390px)");
});
