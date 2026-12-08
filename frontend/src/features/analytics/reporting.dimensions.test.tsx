/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { reportingStoryEvaluation } from "../../testing/reporting.fixtures";
import { DimensionChips } from "./reporting.dimensions";
import type { ReportingSelection } from "./reporting.model";

afterEach(cleanup);

function chips(selection: ReportingSelection) {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <DimensionChips
          selection={selection}
          productLabel="Suite"
          initiativeLabel="DACH expansion"
          onChange={() => {}}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const base = reportingStoryEvaluation.selection;

describe("the profile chip", () => {
  it.each(["workspace", "team", "owner"] as const)(
    "leaves a %s scope unnamed, since Record scope names it",
    (kind) => {
      chips({ ...base, scope: { kind } });
      expect(document.querySelector(".badge")).toBeNull();
    },
  );

  it("names an initiative or a product before the scope", () => {
    chips({ ...base, scope: { kind: "owner" }, initiative_id: "i-dach" });
    expect(
      screen.getByText(englishCopy["analytics.overview.profileInitiative"]),
    ).toBeTruthy();
    cleanup();
    chips({ ...base, scope: { kind: "owner" }, product_id: "p-suite" });
    expect(
      screen.getByText(englishCopy["analytics.overview.profileProduct"]),
    ).toBeTruthy();
  });
});
