import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { chromium, expect } from "@playwright/test";

const [origin, task, mail] = process.argv.slice(2);
assert.match(origin, /^https:\/\/127\.0\.0\.1:\d+$/);
const cookies = JSON.parse(readFileSync(0, "utf8"));
const browser = await chromium.launch();
try {
  const context = await browser.newContext({
    ignoreHTTPSErrors: true,
    locale: "en-US",
    serviceWorkers: "block",
  });
  await context.addCookies(
    Object.entries(cookies).map(([name, value]) => ({
      name,
      value,
      url: origin,
      secure: true,
    })),
  );
  context.setDefaultTimeout(15000);
  await context.addInitScript(() =>
    localStorage.setItem("margince.workspaceSlug", "seed"),
  );
  await context.route("**/*", (route) => {
    const url = new URL(route.request().url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname.startsWith("/v1/")) return route.continue();
    if (url.pathname === "/") return route.fulfill({ path: "dist/index.html" });
    if (/^\/(assets|locales)\/[\w.~/-]+$/.test(url.pathname))
      return route.fulfill({ path: `dist${url.pathname}` });
    return route.continue();
  });
  const writes = [];
  context.on("request", (request) => {
    const path = new URL(request.url()).pathname;
    if (path.endsWith("/draft-email") || path.endsWith("/send-email"))
      writes.push(path);
  });
  const openTask = async () => {
    const page = await context.newPage();
    await page.goto(`${origin}/#/home?task=${task}`);
    const follow = page
      .getByRole("button", { name: "Draft follow-up", exact: true })
      .first();
    await expect(follow).toBeEnabled({ timeout: 15000 });
    return { page, follow };
  };
  const stale = await openTask();
  const { page, follow } = await openTask();
  const endpoint = `/v1/activities/${mail}/draft-email`;
  const [draft] = await Promise.all([
    page.waitForResponse((r) => new URL(r.url()).pathname === endpoint),
    follow.click(),
  ]);
  const guard = draft.request().postDataJSON().follow_up_guard;
  assert.equal(guard.task_id, task);
  assert.equal(draft.status(), 200);
  const { body } = await draft.json();
  assert.match(body, /Would you like to discuss the offer\?/);
  await expect(
    page.getByText("Would you like to discuss the offer?").first(),
  ).toBeVisible();

  const complete = await context.request.patch(
    `${origin}/v1/activities/${task}`,
    {
      headers: { "If-Match": String(guard.task_version) },
      data: { is_done: true },
    },
  );
  assert.equal(complete.status(), 200);
  await stale.follow.click();
  await expect(
    stale.page
      .getByText("Email unavailable. Check whether you replied.")
      .first(),
  ).toBeVisible();
  assert.deepEqual(writes, [endpoint]);
} finally {
  await browser.close();
}
