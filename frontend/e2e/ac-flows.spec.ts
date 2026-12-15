// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { meFixture } from "../src/testing/mefixture";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { copy } from "./copy";
import { seededViews } from "./mockapi/fixtures";
import { expectShellRendered } from "./screens";
import { mockApi, servePrincipal } from "./seed";
import { pageOverflow, textsOf } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

// The desktop read of the Decisions view: its 390px twin in ac.spec.ts cannot
// see a row that only a laptop's stylesheet hides.
test("AC-inbox: the staged decision is in the Decisions view", async ({
  page,
}) => {
  await page.goto("/#/home?queue=1&queue_view=decisions");
  await expect(
    page.getByText(/Send the follow-up to Anna Weber/).first(),
  ).toBeVisible();
  // Selecting the proposal shows the draft and its answers in this drawer.
  await page.locator(".home-queue li button.home-q").first().click();
  const decision = page.getByRole("dialog");
  await expect(decision).toHaveCount(1);
  await expect(decision.getByText("Hi Anna", { exact: false })).toBeVisible();
  for (const name of [de["decision.reject"], de["brief.approval.email"]]) {
    await expect(
      decision.getByRole("button", { name, exact: true }),
    ).toBeVisible();
  }
});

test("AC-settings: the passport list is metadata-only and strikes revoked rows", async ({
  page,
}) => {
  // Passports are a credential the COLLEAGUE holds, so they live on AI assistants,
  // behind "For developers": a reader connecting an AI tool never meets one.
  await page.goto("/#/settings/agents");
  await expect(page.getByText("Marcus' Claude", { exact: true })).toBeHidden();
  await page.getByText(de["aiAccess.dev.title"], { exact: true }).click();
  await expect(page.getByText("Marcus' Claude", { exact: true })).toBeVisible();
  // A revoked passport can do nothing more, so it waits behind a toggle.
  await expect(page.getByText("Alter Runner")).toHaveCount(0);
  await page
    .getByRole("button", {
      name: de["settings.passportsShowRevoked_one"].replace("{count}", "1"),
    })
    .click();
  const revoked = page.locator('[data-passport="pp-2"]');
  await expect(revoked.getByText("widerrufen")).toBeVisible();
  // Struck on the name rather than across the whole row. The row also carries
  // the dates and the standing, and a line through those makes them hard to read.
  await expect(revoked.getByText("Alter Runner")).toHaveCSS(
    "text-decoration-line",
    "line-through",
  );
  // no token is ever re-disclosed on this surface
  await expect(page.getByText(/mgp_/)).toHaveCount(0);
});

test("AC-onboarding-1: onboarding is the rail-less conversational shell", async ({
  page,
}) => {
  // Onboarding is the conversational shell: a focused, rail-less flow whose
  // journey is a conversation thread, not a stepper.
  //
  // The flow opens on the gate: one question, centred, before any thread
  // exists. So the AC asserts rail-less and no stepper against that first
  // surface, and that the single question is the whole ask.
  //
  // That first screen belongs to an installation nobody has described yet.
  // Under the global seed the journey is finished, and a finished reader on
  // this route is sent to the Brief. So this AC layers the unstarted journey on
  // top (the most recently registered route answers first).
  await mockApi(page, { journey: "unstarted" });
  await page.goto("/#/onboarding");
  await expect(page.locator("nav.rail")).toHaveCount(0);
  await expect(page.locator(".stepper")).toHaveCount(0);
  await expect(page.getByLabel("Website-Adresse")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Website analysieren" }),
  ).toBeVisible();
  // The thread belongs to the working view, not the gate.
  await expect(
    page.getByRole("log", { name: "Einrichtungsgespräch" }),
  ).toHaveCount(0);
});

test("AC-create-1: a contact is created from the list and lands on its 360", {
  tag: "@smoke",
}, async ({ page }) => {
  await page.goto("/#/contacts");
  await page.getByRole("button", { name: de["create.contact"] }).click();
  await page.getByLabel(de["create.fullName"]).fill("Peter Neu");
  await page
    .getByLabel(de["create.email"], { exact: true })
    .fill("peter@neu.example");
  const quick = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/contacts/quick-capture"),
  );
  await page.getByRole("button", { name: de["create.saveContact"] }).click();
  await quick;
  await expect(page).toHaveURL(/#\/contacts\/p-new$/);
});

test("AC-create-1b: anything under More details saves through the full create", async ({
  page,
}) => {
  await page.goto("/#/contacts");
  await page.getByRole("button", { name: de["create.contact"] }).click();
  await page.getByLabel(de["create.fullName"]).fill("Peter Neu");
  await page
    .getByLabel(de["create.email"], { exact: true })
    .fill("peter@neu.example");
  await page.getByText(de["create.moreDetails"], { exact: true }).click();
  await page.getByLabel(de["create.firstName"]).fill("Peter");
  const full = page.waitForRequest(
    (request) =>
      request.method() === "POST" && request.url().endsWith("/contacts"),
  );
  await page.getByRole("button", { name: de["create.saveContact"] }).click();
  await full;
  await expect(page).toHaveURL(/#\/contacts\/p-new$/);
});

test("AC-create-2: the palette's New-deal action opens the create form; only open stages offered", async ({
  page,
}) => {
  await page.goto("/#/deals/new");
  // Scope to the create dialog. The deals list also renders a stage filter
  // select, over all stages, whose name contains "Phase". A page-wide
  // getByLabel would match both. The create form's stage select lives inside
  // the modal and offers open stages only.
  const stageSelect = page.getByRole("dialog").getByLabel("Phase");
  await expect(stageSelect).toBeVisible();
  // The choices exist only while the popup is open, and the popup is portalled
  // to the body. So it is located from the page, not from inside the dialog.
  await stageSelect.click();
  const stageNames = await textsOf(
    page.locator('[role="listbox"]').getByRole("option"),
  );
  expect(stageNames.filter(Boolean)).toEqual([
    "Qualify",
    "Proposal",
    "Negotiation",
  ]);
  // The list is put away the way it was opened, with a second press on the
  // trigger. Not Escape: the surrounding Modal listens for it too and would
  // close the whole create form.
  await stageSelect.click();
  await expect(page.locator('[role="listbox"]')).toHaveCount(0);
  await page.getByLabel("Deal-Name").fill("Neuer Deal");
  await page
    .getByRole("dialog")
    .getByRole("textbox", { name: de["deals.amount"], exact: true })
    .fill("480");
  await page.getByRole("button", { name: "Erstellen" }).click();
  await expect(page).toHaveURL(/#\/deals\/d-new$/);
});

test("AC-create-3: a company created with a domain offers the contacts on it, none ticked", async ({
  page,
}) => {
  // A reader who may link contacts to a company, which the shared admin is not.
  await servePrincipal(
    page,
    meFixture({
      allow: {
        company: ["read", "create", "update"],
        contact: ["read", "update"],
        relationship: ["read", "create"],
      },
    }),
  );
  await page.goto("/#/companies");
  await page.getByRole("button", { name: de["create.company"] }).click();
  await page
    .getByLabel(`${de["create.displayName"]} *`)
    .fill("Nordlicht Logistik GmbH");
  await page.getByRole("button", { name: de["field.addDomain"] }).click();
  await page
    .getByLabel(`${de["field.domain"]} *`)
    .fill("nordlicht-logistik.example");
  await page.getByRole("button", { name: "Erstellen", exact: true }).click();
  await expect(page).toHaveURL(/#\/companies\/o-new$/);

  const dialog = page.getByRole("dialog", {
    name: de["co.domainContacts.dialogTitle"],
  });
  const ticks = dialog.getByRole("checkbox");
  await expect(ticks).toHaveCount(2);
  await expect(dialog.getByRole("checkbox", { checked: true })).toHaveCount(0);
  await expect(
    dialog.getByRole("button", { name: de["co.domainContacts.linkNone"] }),
  ).toBeDisabled();

  await dialog.getByRole("checkbox", { name: /Anja Petersen/ }).check();
  const sent = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/companies/o-new/link-contacts"),
  );
  await dialog
    .getByRole("button", { name: copy(de["co.domainContacts.link_one"]) })
    .click();
  expect((await sent).postDataJSON()).toEqual({ contact_ids: ["p-anja"] });
  await expect(dialog).toBeHidden();
});

// AC-filters-and-views: authoring a dynamic list's filter in the product.
//
// `filters` in CORE_SCREENS (screens.ts) puts the screen in the 390px and axe
// passes. These hold what needs a browser: a written clause's width, the
// address across a reload, and the way from the library to a list.
test.describe("filters and views", () => {
  // Every clause below is authored through the picker, the way a reader
  // authors one, rather than by seeding a tree in code. The claim is that a
  // human can build this filter.
  async function authorIndustryIs(page: Page) {
    await page.getByRole("button", { name: "Bedingung hinzufügen" }).click();
    await page.getByRole("combobox", { name: "Feld" }).click();
    await page.getByRole("option", { name: "Branche" }).click();
    await page.getByRole("combobox", { name: "Operator" }).click();
    await page.getByRole("option", { name: "ist", exact: true }).click();
    await page.getByRole("textbox", { name: "Wert" }).fill("automotive");
  }

  // The badge's wording is held in vitest, which reads no CSS. This holds that
  // the stylesheet leaves it on screen beside the clause.
  test("AC-filters-and-views-2: a custom field says it is one, on screen", async ({
    page,
  }) => {
    await page.goto("/#/filters/companies");
    await expectShellRendered(page);
    await page.getByRole("button", { name: "Bedingung hinzufügen" }).click();
    await page.getByRole("combobox", { name: "Feld" }).click();
    await page.getByRole("option", { name: "fleet size" }).click();
    await expect(page.getByText("Eigenes Feld", { exact: true })).toBeVisible();
  });

  // The 390px sweep visits the library. A written condition adds a clause row
  // of three controls, a different width problem, so it is measured here.
  test("at 390px a written condition fits without scrolling sideways, under one heading", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/#/filters/companies");
    await expectShellRendered(page);
    await authorIndustryIs(page);

    await expect(page.getByText("Passende Unternehmen: 812")).toBeVisible();
    expect(await pageOverflow(page)).toEqual([]);
    await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
  });

  test("AC-filters-and-views-1: the object tab is part of the address", async ({
    page,
  }) => {
    await page.goto("/#/filters/deals");
    await expectShellRendered(page);
    const objects = page.getByRole("combobox", { name: "Datensatztyp" });
    await expect(objects).toHaveText("Deals");

    // "Kontakte": `filters.tab.contacts` is a different key from the nav's, and
    // the catalog gives both the same word. The tab says what every other
    // surface says.
    await objects.click();
    await page.getByRole("option", { name: "Kontakte" }).click();
    await expect(page).toHaveURL(/#\/filters\/contacts$/);

    // Reloaded, not just navigated: the tab is where you are, so a shared link
    // and a refresh have to land on the same object.
    await page.reload();
    await expect(objects).toHaveText("Kontakte");
  });

  test("AC-filters-and-views-9: a list's view opens on its list from the library, and a built view's tab opens it in the library", async ({
    page,
  }) => {
    const byName = {
      id: "v-by-name",
      resource: "contacts",
      name: "Nach Name",
      owner_id: "u1",
      shared_scope: "private",
      query: { list: { q: "", sort: "full_name", filters: {} } },
      version: 1,
    };
    await page.route(/\/v1\/views(\?.*)?$/, (route) => {
      if (route.request().method() !== "GET") return route.fallback();
      const resource = new URL(route.request().url()).searchParams.get(
        "resource",
      );
      const views = [...seededViews, byName].filter(
        (view) => resource === null || view.resource === resource,
      );
      return route.fulfill({
        json: { data: views, page: { next_cursor: null, has_more: false } },
      });
    });
    await settleAnimations(page);
    await page.goto("/#/filters");
    const row = page.getByRole("row").filter({ hasText: "Nach Name" });
    await expect(
      row.getByText(de["filters.library.savedOn.contacts"]),
    ).toBeVisible();
    await row.getByRole("link", { name: "Nach Name" }).click();
    await expect(page).toHaveURL(/#\/contacts\?per=25&sort=full_name$/);
    await expect(
      page.getByRole("button", { name: "Nach Name", exact: true }),
    ).toHaveAttribute("aria-pressed", "true");

    const built = page.getByRole("link", {
      name: de["views.opensInFilters"].replace("{name}", "Contacts I own"),
    });
    await expect(built).not.toHaveAttribute("aria-pressed");
    await expectNoAaViolations(page, "contacts — a link tab on the rail");
    await built.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/#\/filters\/contacts\/v-owned$/);
    await expect(
      page.getByRole("heading", { level: 1, name: "Contacts I own" }),
    ).toBeVisible();
  });
});
