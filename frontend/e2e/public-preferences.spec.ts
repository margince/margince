import { expect, type Page, test } from "@playwright/test";
import { de } from "../src/i18n/de";

// The two pages a recipient reaches from a message, opened as a contact opens
// them: from the address in the mail, in a browser. What each page does with an
// answer is unit tested beside it. Held here is what needs a real browser: the
// width of a phone, and a press made with the keyboard alone.
//
// The API is mocked: a preference token is minted only by sending a message.

const TOKEN = "pref_e2e_token";
const PURPOSE = "business_correspondence";

type Sent = { method: string; url: string };

const CENTER = {
  masked_email: "m•••••@example.com",
  workspace_name: "Demo Workspace",
  refused: [],
  purposes: [
    {
      key: "transactional",
      label: "Deal & service messages",
      state: "unknown",
      locked: true,
      grant_needs_confirmation: false,
      choice: "no_objection",
      can_opt_in: false,
    },
    {
      key: PURPOSE,
      label: "Direct correspondence",
      state: "unknown",
      locked: false,
      grant_needs_confirmation: false,
      choice: "no_objection",
      can_opt_in: true,
    },
  ],
};

// Stands in for the public edge and records every request. On this surface
// the wire is the contract.
async function mockPublicEdge(page: Page, sent: Sent[]) {
  await page.route("**/v1/public/preferences/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    sent.push({ method: request.method(), url: url.pathname + url.search });

    if (url.pathname.endsWith(`/${TOKEN}`)) {
      await route.fulfill({ json: CENTER });
      return;
    }
    if (url.pathname.endsWith("/unsubscribe")) {
      await route.fulfill({ json: { unsubscribed: [PURPOSE] } });
      return;
    }
    await route.fulfill({
      status: 404,
      json: { title: "Not Found", status: 404, code: "not_found" },
    });
  });
}

test.describe("the pages a message links to", () => {
  // 320px is the narrowest screen worth supporting, and this page is read
  // on a phone more often than not.
  test("both pages fit a 320px screen", async ({ page }) => {
    await mockPublicEdge(page, []);
    await page.setViewportSize({ width: 320, height: 640 });

    for (const address of [
      `/#/unsubscribe/${TOKEN}/${PURPOSE}`,
      `/#/preferences/${TOKEN}`,
    ]) {
      await page.goto(address);
      await expect(page.locator("h1").first()).toBeVisible();
      const overflows = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth + 1,
      );
      expect(overflows, `${address} scrolls sideways at 320px`).toBe(false);
    }
  });

  // Somebody who cannot use a mouse must still be able to stop the email.
  test("the unsubscribe press is reachable by keyboard alone", async ({
    page,
  }) => {
    const sent: Sent[] = [];
    await mockPublicEdge(page, sent);
    await page.goto(`/#/unsubscribe/${TOKEN}/${PURPOSE}`);

    const button = page.getByRole("button", {
      name: de["prefs.unsub.confirm"],
    });
    await expect(button).toBeVisible();
    await button.focus();
    await page.keyboard.press("Enter");

    await expect(
      page.getByRole("heading", { name: de["prefs.unsub.doneTitle"] }),
    ).toBeVisible();
    expect(sent.some((r) => r.method === "POST")).toBe(true);
  });
});
