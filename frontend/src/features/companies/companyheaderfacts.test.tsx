/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { CompanyHeadLines } from "./companyheaderfacts";
import { COMPANY_LEADS_VIEW } from "./companyleads.fixtures";

type Company360 = components["schemas"]["Company360"];

const NO_WAY_IN: Company360["strength"] = {
  score: 0,
  bucket: "none",
  contact_count: 0,
  contributor_contact_id: null,
  factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
};

afterEach(cleanup);

function renderInApp(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("CompanyHeadLines", () => {
  it("draws nothing for an account nobody has a way into", () => {
    const { container } = renderInApp(
      <CompanyHeadLines
        view={{ ...COMPANY_LEADS_VIEW, strength: NO_WAY_IN }}
      />,
    );
    expect(container.textContent).toBe("");
  });

  it("draws nothing while the 360 is still loading", () => {
    const { container } = renderInApp(
      <CompanyHeadLines
        view={{
          ...COMPANY_LEADS_VIEW,
          strength: { ...NO_WAY_IN, contributor_contact_id: "p-1" },
        }}
        loading
      />,
    );
    expect(container.textContent).toBe("");
  });
});
