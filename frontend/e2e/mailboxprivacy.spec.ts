import { expect, type Page, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { mockApi } from "./seed";

// The mailbox-privacy surfaces, asserted in the language they ship in.
//
// Every string here is a claim about who may read somebody's mail, so the words
// are the product rather than decoration: "held until classified" and "shared
// with the team" are the difference between a colleague seeing a message and
// not. A screen whose German drifted would still pass a typecheck and still
// render, and nobody would notice until a customer read it.
//
// The suite runs against the network-edge mock (`mockApi`), so it is hermetic
// and runs in CI. Point BASE_URL at a live stack to run the same assertions
// unmocked.

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

// A mailbox's posture sits under its account on Connections.
async function openMailboxPosture(page: Page) {
  const row = page.getByTestId("connector-gmail-mail-posture");
  await expect(row).toBeVisible();
  return row;
}

test("AC-mailbox-1: a mailbox says who may read it, and refuses shared without the opt-in", async ({
  page,
}) => {
  await page.goto("/#/settings/connections");
  const row = await openMailboxPosture(page);
  await expect(row).toBeVisible();

  // The stored posture, and the sentence saying what it does.
  await expect(row).toContainText("Sichtbarkeit der E-Mails");
  await expect(row).toContainText("Bis zur Prüfung zurückgehalten");
  await expect(row).toContainText(
    "Neue Nachrichten bleiben auf die Beteiligten beschränkt",
  );
  // The refusal rides on the ROW, not on the option label: a listbox option
  // ellipsises, and the half that gets cut is the reason a reader needs.
  await expect(row).toContainText(
    "muss ein Admin für dieses Unternehmen erlauben",
  );

  await row.getByRole("combobox").click();
  const shared = page.getByRole("option", { name: "Mit dem Team geteilt" });
  await expect(shared).toHaveAttribute("aria-disabled", "true");
  await expect(
    page.getByRole("option", { name: "Immer zurückgehalten" }),
  ).not.toHaveAttribute("aria-disabled", "true");
});

// The senders list opens in a drawer from its summary row on the Activity tab.
async function openSenders(page: Page) {
  await page.goto("/#/settings/connections/activity");
  await page
    .getByRole("button", {
      name: de["connectionOutcomes.viewNamed"].replace(
        "{name}",
        de["senders.title"],
      ),
    })
    .click();
  const drawer = page.getByRole("dialog", { name: de["senders.title"] });
  await expect(
    drawer.getByRole("searchbox", { name: de["senders.search"] }),
  ).toBeVisible();
  await drawer.getByRole("button", { name: de["senders.browse"] }).click();
  return drawer;
}

// A sender's verbs sit in its row's menu, named by the address.
async function openRowMenu(page: Page, address: string) {
  await page
    .getByRole("button", {
      name: de["table.rowActions"].replace("{name}", address),
    })
    .click();
}

test("AC-mailbox-4: the Senders page shows every decision and takes an overrule", async ({
  page,
}) => {
  const senders = await openSenders(page);
  await expect(senders).toBeVisible();
  await expect(senders).toContainText(de["senders.kind.contact"]);
  await expect(senders).toContainText(de["senders.kind.newsletter"]);
  await expect(senders).toContainText(de["senders.kind.personal"]);

  const row = senders.locator("tr", { hasText: "news@substack.com" });
  await openRowMenu(page, "news@substack.com");
  await page
    .getByRole("button", { name: de["senders.markBusiness"], exact: true })
    .click();
  // An overruled row says whose answer stands, because the reader auditing this
  // list needs to tell their own decisions from the classifier's.
  await expect(row).toContainText(de["senders.byYou"]);
  await openRowMenu(page, "news@substack.com");
  await expect(
    page.getByRole("button", { name: de["senders.withdraw"], exact: true }),
  ).toBeVisible();
});
