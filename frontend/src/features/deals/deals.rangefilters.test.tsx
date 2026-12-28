/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { ListSurface } from "../../design-system/listsurface";
import { type Locale, LocaleProvider, useLocale, useT } from "../../i18n";
import { de } from "../../i18n/de";
import { en as englishCopy } from "../../i18n/en";
import { useCompanyZone } from "../../lib/companyzone";
import { withheldDealDials } from "../../lib/dealranges";
import { openFilterValues } from "../../testing/listquery.testkit";
import { openViewStep } from "../../testing/listview.testkit";
import { dealRangeChips } from "./deals.rangefilters";

// The deal list's commercial dials as a reader meets them in the filter bar.
// Each is picked or typed, applied as one row, and named again after a reload.

afterEach(cleanup);

/** The filter bar with the commercial dials, holding its own state. */
function Bar({
  initial = {},
  baseCurrency = "EUR",
  refused = [],
  seen,
}: Readonly<{
  initial?: Record<string, string>;
  baseCurrency?: string;
  refused?: readonly string[];
  seen?: (filters: Record<string, string>) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useCompanyZone();
  const [chosen, setChosen] = useState(initial);
  return (
    <ListSurface
      chips={dealRangeChips({
        words: { t, locale, zone },
        filters: chosen,
        baseCurrency,
        withheld: withheldDealDials({
          baseCurrency,
          readsCompanies: true,
          refused,
        }),
        leading: ["EUR", "USD"],
      })}
      chosen={chosen}
      onChipChange={(key, value) => {
        const next = { ...chosen, [key]: value };
        setChosen(next);
        seen?.(next);
      }}
    >
      <p>rows</p>
    </ListSurface>
  );
}

function renderBar(props: Parameters<typeof Bar>[0], locale: Locale = "en") {
  return render(
    <LocaleProvider initial={locale}>
      <Bar {...props} />
    </LocaleProvider>,
  );
}

async function openAttribute(name: string) {
  const user = userEvent.setup();
  await openFilterValues(user, name);
  return user;
}

describe("the deal list's commercial filters", () => {
  it("narrows to this fiscal quarter as a word the view keeps", async () => {
    let filters: Record<string, string> = {};
    renderBar({ seen: (next) => (filters = next) });
    const user = await openAttribute("Close date");
    await user.click(
      screen.getByRole("radio", {
        name: englishCopy["reporting.this_quarter"],
      }),
    );
    expect(filters).toEqual({ close_day: "this_quarter" });
    expect(
      screen.getByRole("group", { name: "Close date: This fiscal quarter" }),
    ).toBeInTheDocument();
  });

  it("applies a typed value range in the base currency's minor units", async () => {
    let filters: Record<string, string> = {};
    renderBar({ seen: (next) => (filters = next) });
    const user = await openAttribute("Total we bill over the whole contract");
    await user.type(
      screen.getByRole("textbox", { name: "At least (EUR)" }),
      "20000",
    );
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(filters).toEqual({ value: "2000000.." });
    expect(
      screen.getByRole("group", {
        name: /^Total we bill over the whole contract: From €20,000\.00$/,
      }),
    ).toBeInTheDocument();
  });

  it("refuses to apply a range with neither end", async () => {
    renderBar({});
    await openAttribute("Total we bill over the whole contract");
    expect(screen.getByRole("button", { name: "Apply" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(
      screen.getByText(englishCopy["deals.rangeEmpty"]),
    ).toBeInTheDocument();
  });

  it("keeps the menu open while a day is picked in the calendar", async () => {
    let filters: Record<string, string> = {};
    renderBar({ seen: (next) => (filters = next) });
    const user = await openAttribute("Close date");
    await user.click(screen.getByRole("button", { name: "Choose date: From" }));
    const calendar = await screen.findByRole("dialog", {
      name: "Choose date: From",
    });
    await user.click(within(calendar).getByRole("button", { name: "Today" }));
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(filters.close_day).toMatch(/^\d{4}-\d{2}-\d{2}\.\.$/);
  });

  it("names a range that arrived in the address", () => {
    renderBar({
      initial: { close_day: "2026-10-01..2026-12-31", value: "..5000000" },
    });
    expect(
      screen.getByRole("group", {
        name: "Close date: 01/10/2026 – 31/12/2026",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("group", {
        name: /^Total we bill over the whole contract: Up to €50,000\.00$/,
      }),
    ).toBeInTheDocument();
  });

  it("names an applied country in the reader's language", () => {
    renderBar({ initial: { country: "VN" } }, "vi");
    expect(
      screen.getByRole("group", { name: "Quốc gia: Việt Nam" }),
    ).toBeInTheDocument();
  });

  it("offers countries by name in the reader's language", async () => {
    let filters: Record<string, string> = {};
    renderBar({ seen: (next) => (filters = next) }, "de");
    const user = userEvent.setup();
    await openViewStep(user, de["table.filters"], document.body, "de");
    await user.click(screen.getByRole("button", { name: "Land" }));
    await user.click(screen.getByRole("radio", { name: "Deutschland" }));
    expect(filters).toEqual({ country: "DE" });
  });

  it("offers no value dial before the base currency is known", async () => {
    renderBar({ baseCurrency: "" });
    const step = await openViewStep(userEvent.setup(), "Filters");
    expect(
      within(step).queryByRole("button", {
        name: englishCopy["deals.filterValue"],
      }),
    ).toBeNull();
    expect(
      within(step).getByRole("button", { name: "Currency" }),
    ).toBeInTheDocument();
  });

  it.each([
    {
      refused: ["value_min", "value_max", "currency"],
      gone: ["Total we bill over the whole contract", "Currency"],
      kept: ["Country", "Close date"],
    },
    {
      refused: ["country"],
      gone: ["Country"],
      kept: ["Total we bill over the whole contract", "Currency", "Close date"],
    },
  ])(
    "offers no dial the server refuses this role: $refused",
    async ({ refused, gone, kept }) => {
      renderBar({ refused });
      const step = await openViewStep(userEvent.setup(), "Filters");
      for (const name of gone) {
        expect(within(step).queryByRole("button", { name })).toBeNull();
      }
      for (const name of kept) {
        expect(within(step).getByRole("button", { name })).toBeInTheDocument();
      }
    },
  );
});
