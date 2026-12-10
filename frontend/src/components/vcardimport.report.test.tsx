// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { VCardImportReport } from "./vcardimport.report";

type Report = components["schemas"]["VCardImportReport"];

const ADA = "01a04fdf-7a3c-75f6-bdf6-5f868ea3a705";

function show(report: Report, machineRead = false, client = new QueryClient()) {
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <VCardImportReport report={report} machineRead={machineRead} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// The card's name heads its row; a field may repeat it further down.
function rowOf(name: string): HTMLElement {
  const [head] = screen.getAllByText(name);
  const row = head?.closest("li");
  if (!(row instanceof HTMLElement)) {
    throw new Error(`no card row names ${name}`);
  }
  return row;
}

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

describe("the vCard import report", () => {
  it("names every card in file order and what became of it", () => {
    show({
      results: [
        { index: 0, full_name: "Ada Lovelace", outcome: "created" },
        { index: 1, full_name: "Grace Hopper", outcome: "updated" },
        {
          index: 2,
          full_name: "Alan Turing",
          outcome: "needs_review",
          contact_id: ADA,
        },
        {
          index: 3,
          full_name: "Unnamed",
          outcome: "skipped",
          reason: "the card carried no usable name",
        },
      ],
      staged_for_review: 1,
    });

    const rows = within(screen.getByTestId("vcard-import-report")).getAllByRole(
      "listitem",
    );
    expect(rows.map((row) => row.textContent)).toEqual([
      expect.stringContaining("Ada Lovelace"),
      expect.stringContaining("Grace Hopper"),
      expect.stringContaining("Alan Turing"),
      expect.stringContaining("Unnamed"),
    ]);
    expect(rowOf("Alan Turing")).toHaveTextContent(
      en["vcardImport.outcome.needsReview"],
    );
    expect(rowOf("Unnamed")).toHaveTextContent(
      "the card carried no usable name",
    );
  });

  it("counts only the outcomes that occurred, beside the total", () => {
    show({
      results: [
        { index: 0, full_name: "Ada Lovelace", outcome: "created" },
        { index: 1, full_name: "Grace Hopper", outcome: "created" },
        { index: 2, full_name: "Alan Turing", outcome: "skipped" },
      ],
      staged_for_review: 0,
    });

    const summary = screen.getByTestId("vcard-import-summary");
    expect(summary).toHaveTextContent("3 cards");
    expect(summary).toHaveTextContent("2 added");
    expect(summary).toHaveTextContent("1 skipped");
    expect(summary).not.toHaveTextContent("updated");
  });

  // A resemblance points at a candidate the import did not write, so only a
  // written card links its contact.
  it("links the contact a card wrote, and not the one it resembles", () => {
    show({
      results: [
        {
          index: 0,
          full_name: "Ada Lovelace",
          outcome: "created",
          contact_id: ADA,
        },
        {
          index: 1,
          full_name: "Alan Turing",
          outcome: "needs_review",
          contact_id: "01a04fdf-7a3c-75f6-bdf6-5f868ea3a706",
        },
      ],
      staged_for_review: 1,
    });

    expect(screen.getByRole("link", { name: "Ada Lovelace" })).toHaveAttribute(
      "href",
      expect.stringContaining(`#/contacts/${ADA}`),
    );
    expect(screen.queryByRole("link", { name: "Alan Turing" })).toBeNull();
  });

  it("says how many cards wait in the Worklist and opens it", async () => {
    const user = userEvent.setup();
    show({
      results: [
        { index: 0, full_name: "Alan Turing", outcome: "needs_review" },
        { index: 1, full_name: "Ada Lovelace", outcome: "needs_review" },
      ],
      staged_for_review: 2,
    });

    expect(screen.getByTestId("vcard-import-staged")).toHaveTextContent(
      "2 cards wait for your answer in the Worklist",
    );
    await user.click(
      screen.getByRole("button", { name: en["vcardImport.staged.open"] }),
    );
    expect(window.location.hash).toBe("#/worklist");
  });

  it("says nothing about the Worklist when no card waits", () => {
    show({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "created" }],
      staged_for_review: 0,
    });
    expect(screen.queryByTestId("vcard-import-staged")).toBeNull();
  });

  it("offers to convert the lead a skipped card names", async () => {
    const user = userEvent.setup();
    show({
      results: [
        {
          index: 0,
          full_name: "Vera Card",
          outcome: "skipped",
          reason: "this card names somebody who is already a lead",
          lead_id: "lead-7",
        },
      ],
      staged_for_review: 0,
    });

    await user.click(
      screen.getByRole("button", { name: en["contact.leadHeld.convert"] }),
    );
    expect(window.location.hash).toBe("#/leads/lead-7?action=qualify");
  });

  it("shows what the import did with every field, and what the card left out", () => {
    show({
      results: [
        {
          index: 0,
          full_name: "Grace Hopper",
          outcome: "updated",
          fields: [
            { field: "phone", value: "+49301234567", action: "imported" },
            { field: "title", value: "VP Finance", action: "replaced" },
            { field: "address", value: "Hauptstr. 1", action: "kept" },
            { field: "mobile_phone", action: "not_in_card" },
            { field: "website", action: "not_in_card" },
          ],
        },
      ],
      staged_for_review: 0,
    });

    const fields = screen.getByTestId("vcard-import-fields");
    const value = (text: string) => {
      const cell = within(fields).getByText(text).closest(".fieldgrid-value");
      const label = cell?.previousElementSibling;
      if (!(cell instanceof HTMLElement) || !(label instanceof HTMLElement)) {
        throw new Error(`no field row holds ${text}`);
      }
      return { cell, label };
    };
    expect(value("+49301234567").label).toHaveTextContent("Phone");
    expect(value("+49301234567").cell).toHaveTextContent("Imported");
    expect(value("VP Finance").label).toHaveTextContent("Job title");
    expect(value("VP Finance").cell).toHaveTextContent(
      en["vcardImport.field.replaced"],
    );
    expect(value("Hauptstr. 1").cell).toHaveTextContent(
      en["vcardImport.field.kept"],
    );
    expect(fields).toHaveTextContent(en["vcardImport.field.restorable"]);
    expect(screen.getByTestId("vcard-import-absent")).toHaveTextContent(
      `${en["vcardImport.field.notInCard"]} Mobile, Website`,
    );
  });

  // The replaced value is the one a reader checks, so its card arrives open.
  it("opens the fields of a card that replaced a value, and folds the rest", () => {
    show({
      results: [
        {
          index: 0,
          full_name: "Ada Lovelace",
          outcome: "created",
          fields: [
            { field: "name", value: "Ada Lovelace", action: "imported" },
          ],
        },
        {
          index: 1,
          full_name: "Grace Hopper",
          outcome: "updated",
          fields: [
            { field: "title", value: "Rear Admiral", action: "replaced" },
          ],
        },
        { index: 2, full_name: "Alan Turing", outcome: "needs_review" },
      ],
      staged_for_review: 1,
    });

    const toggle = (name: string) =>
      screen.queryByRole("button", { name: `Fields from ${name}'s card` });
    expect(toggle("Ada Lovelace")).toHaveAttribute("aria-expanded", "false");
    expect(toggle("Grace Hopper")).toHaveAttribute("aria-expanded", "true");
    expect(toggle("Alan Turing")).toBeNull();
    expect(screen.getAllByTestId("vcard-import-fields")).toHaveLength(1);
  });

  it("says on the card's line what each action took, and opens its fields on a press", async () => {
    const user = userEvent.setup();
    show({
      results: [
        {
          index: 0,
          full_name: "Ada Lovelace",
          outcome: "updated",
          fields: [
            { field: "email", value: "ada@example.org", action: "imported" },
            { field: "phone", value: "+44 20 7946 0000", action: "imported" },
            { field: "title", value: "Analyst", action: "kept" },
            { field: "website", action: "not_in_card" },
          ],
        },
      ],
      staged_for_review: 0,
    });

    expect(rowOf("Ada Lovelace")).toHaveTextContent(
      "2 fields imported · 1 kept",
    );
    expect(screen.queryByTestId("vcard-import-fields")).toBeNull();
    const toggle = screen.getByRole("button", {
      name: "Fields from Ada Lovelace's card",
    });
    await user.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    const fields = screen.getByTestId("vcard-import-fields");
    expect(
      fields.closest(
        `#${CSS.escape(toggle.getAttribute("aria-controls") ?? "")}`,
      ),
    ).not.toBeNull();
    expect(fields).toHaveTextContent("ada@example.org");
  });

  it("names an outcome and an action this build does not know by the server's own word", async () => {
    // Through JSON, as a newer server sends it: the words are outside the contract's unions.
    const newer: Report = JSON.parse(
      JSON.stringify({
        results: [
          {
            index: 0,
            full_name: "Grace Hopper",
            outcome: "quarantined",
            fields: [
              { field: "phone", value: "+49301234567", action: "merged_later" },
            ],
          },
        ],
        staged_for_review: 0,
      }),
    );
    show(newer);
    await userEvent
      .setup()
      .click(
        screen.getByRole("button", { name: "Fields from Grace Hopper's card" }),
      );

    expect(rowOf("Grace Hopper")).toHaveTextContent("quarantined");
    expect(screen.getByTestId("vcard-import-fields")).toHaveTextContent(
      "merged_later",
    );
  });

  it("says a file held no cards, and offers the CSV import to a seat that may run one", () => {
    const client = new QueryClient();
    client.setQueryData(
      ["me"],
      meFixture({ allow: { import_run: ["read", "create", "update"] } }),
    );
    show({ results: [], staged_for_review: 0 }, false, client);

    expect(screen.getByText(/No cards in this file/)).toBeVisible();
    expect(
      screen.getByRole("link", { name: en["vcardImport.csvImport"] }),
    ).toBeVisible();
  });

  it("offers no CSV import to a seat that may not run one", () => {
    show({ results: [], staged_for_review: 0 });
    expect(screen.getByText(/No cards in this file/)).toBeVisible();
    expect(screen.queryByRole("link")).toBeNull();
  });
});
