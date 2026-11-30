/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { de } from "../../i18n/de";
import type { FilterVocabulary } from "../../lib/filterdata";
import { FiltersScreen } from "./filters";
import { mountFilters } from "./filters.testkit";

// The company filter in German, as a reader authors it. The field and operator
// words are the catalog's, so they are read in the catalog the app ships.

const owner: FilterVocabulary["fields"][number] = {
  name: "owner_id",
  type: "id",
  operators: ["eq", "neq", "in", "exists"],
  custom: false,
  references: "app_user",
};

const COMPANY_VOCAB: FilterVocabulary = {
  resource: "company",
  fields: [
    owner,
    {
      name: "industry",
      type: "text",
      operators: ["eq", "neq", "in", "contains", "exists"],
      custom: false,
    },
    {
      name: "cf_fleet_size",
      type: "number",
      operators: ["eq", "neq", "gt", "gte", "lt", "lte", "in", "exists"],
      custom: true,
    },
    {
      name: "lifecycle",
      type: "picklist",
      operators: ["eq", "neq", "in", "exists"],
      custom: false,
      options: ["prospect", "customer", "churned"],
    },
    {
      name: "tag",
      type: "id",
      operators: ["eq", "neq", "in", "exists"],
      custom: false,
      references: "tag",
    },
  ],
};

// Two rows against a count of 812, so the page shows a sample of the matches.
const PREVIEW = {
  match_count: 812,
  columns: ["id", "name", "industry"],
  rows: [
    { id: "o1", name: "Brandt Automotive", industry: "automotive" },
    { id: "o2", name: "Kessler Fahrzeugbau", industry: "automotive" },
  ],
};

function mountCompanies() {
  const mounted = mountFilters(
    { preview: PREVIEW, vocabularies: { company: COMPANY_VOCAB } },
    "de",
  );
  render(<FiltersScreen id="companies" />, { wrapper: mounted.wrapper });
  return mounted;
}

const optionTexts = () =>
  within(screen.getByRole("listbox"))
    .getAllByRole("option")
    .map((option) => option.textContent?.trim());

const fields = () => screen.getAllByRole("combobox", { name: "Feld" });
const operators = () => screen.getAllByRole("combobox", { name: "Operator" });

async function addCondition(user: UserEvent) {
  const [add] = await screen.findAllByRole("button", {
    name: "Bedingung hinzufügen",
  });
  if (!add) throw new Error("the page offers no Add condition");
  await user.click(add);
}

async function authorIndustryIs(user: UserEvent) {
  await addCondition(user);
  await pickOption(user, fields()[0], "Branche");
  await pickOption(user, operators()[0], "ist");
  await user.type(screen.getByRole("textbox", { name: "Wert" }), "automotive");
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("the company filter, in German", () => {
  it("is a field, an operator its type admits, and a value, counted by the server", async () => {
    const user = userEvent.setup();
    mountCompanies();

    expect(
      await screen.findByText(
        "Füge eine Bedingung hinzu, um zu sehen, wie viele Unternehmen passen.",
      ),
    ).toBeVisible();
    await addCondition(user);
    await user.click(fields()[0]);
    expect(optionTexts()).toEqual([
      "Branche",
      "Lebenszyklus",
      "Tags",
      "Verantwortlich",
      "fleet size",
    ]);
    await user.click(screen.getByRole("option", { name: "Branche" }));

    await user.click(operators()[0]);
    expect(optionTexts()).toEqual([
      "ist",
      "ist nicht",
      "ist eines von",
      "enthält",
      "hat einen Wert",
    ]);
    await user.click(screen.getByRole("option", { name: "ist" }));
    await user.type(
      screen.getByRole("textbox", { name: "Wert" }),
      "automotive",
    );

    expect(await screen.findByText("Passende Unternehmen: 812")).toBeVisible();
  });

  it("offers a custom field beside the core ones, says it is one, and gives it its type's operators", async () => {
    const user = userEvent.setup();
    mountCompanies();

    await addCondition(user);
    await pickOption(user, fields()[0], "fleet size");
    expect(screen.getByText("Eigenes Feld")).toBeVisible();

    await user.click(operators()[0]);
    expect(optionTexts()).toEqual([
      "ist",
      "ist nicht",
      "ist größer als",
      "ist mindestens",
      "ist kleiner als",
      "ist höchstens",
      "ist eines von",
      "hat einen Wert",
    ]);
  });

  it("joins two conditions through the word between them, narrows a tag, and nests the other join", async () => {
    const user = userEvent.setup();
    mountCompanies();

    await addCondition(user);
    await addCondition(user);
    expect(fields()).toHaveLength(2);

    const andWord = de["filters.connector.and"]
      .replace("{word}", "und")
      .replace("{other}", "oder");
    const orWord = de["filters.connector.or"]
      .replace("{word}", "oder")
      .replace("{other}", "und");
    const matchAll = screen.getAllByRole("button", { name: andWord });
    expect(matchAll).toHaveLength(1);
    await user.click(matchAll[0]);
    expect(screen.getAllByRole("button", { name: orWord })).toHaveLength(1);

    await pickOption(user, fields()[0], "Tags");
    await user.click(operators()[0]);
    expect(optionTexts()).toEqual([
      "enthalten",
      "enthalten nicht",
      "enthalten mindestens eines von",
      "enthalten welche oder keine",
    ]);
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("button", { name: "Gruppe hinzufügen" }));
    expect(screen.getByText("Alle davon")).toBeVisible();
    expect(fields()).toHaveLength(3);
  });

  it("previews the matching rows in the reader's words, as a sample of the matches", async () => {
    const user = userEvent.setup();
    const { seen } = mountCompanies();

    await authorIndustryIs(user);

    expect(
      await screen.findByRole("heading", {
        level: 2,
        name: "Passende Datensätze",
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("cell", { name: "Brandt Automotive" }),
    ).toBeVisible();
    expect(
      screen.getByRole("cell", { name: "Kessler Fahrzeugbau" }),
    ).toBeVisible();
    expect(
      screen.getAllByRole("cell", { name: "Automobilindustrie" }),
    ).toHaveLength(2);
    expect(screen.queryByRole("cell", { name: "automotive" })).toBeNull();
    expect(screen.getByText("Ein Ausschnitt der Treffer")).toBeVisible();
    const asked = seen.filter((sent) => sent.url.includes("/filters/preview"));
    expect(JSON.stringify(asked.at(-1)?.body)).toContain(
      '"field":"industry","op":"eq","value":"automotive"',
    );
  });
});
