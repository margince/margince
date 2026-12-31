// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ManualCompanySetup } from "./manual-company-setup";

// The company form a new workspace fills in by hand.

const COMPANY: components["schemas"]["CompanyProfile"] = {
  company_id: "00000000-0000-4000-8000-000000000010",
  display_name: "Acme",
  website: "acme.test",
  offer_summary: "We sell field service software",
  icp: "Operations leads at mid-market installers",
};

function routeBody(path: string): unknown {
  if (path === "/v1/company") {
    return COMPANY;
  }
  throw new Error(`unstubbed request: ${path}`);
}

function Providers({ children }: Readonly<{ children: ReactNode }>) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("ManualCompanySetup save refusals", () => {
  it("says in the reader's words that the company name is too long", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(String(input), init);
        const path = new URL(request.url).pathname;
        if (request.method === "PUT" && path === "/v1/company") {
          return Response.json(
            {
              title: "Unprocessable Entity",
              status: 422,
              code: "validation_error",
              detail: "the request failed validation",
              details: {
                errors: [
                  {
                    field: "display_name",
                    code: "too_long",
                    message: "a company name is at most 120 characters",
                    max: 120,
                  },
                ],
              },
            },
            { status: 422 },
          );
        }
        return Response.json(routeBody(path));
      }),
    );
    render(
      <Providers>
        <ManualCompanySetup />
      </Providers>,
    );
    for (const box of screen.getAllByRole("textbox")) {
      await user.type(box, "Acme");
    }
    await user.click(
      screen.getByRole("button", {
        name: en["settings.companyCreateWorkspace"],
      }),
    );

    expect(
      await screen.findByText("Company name: at most 120 characters."),
    ).toBeTruthy();
    expect(screen.queryByText(/failed validation/)).toBeNull();
  });
});

describe("ManualCompanySetup once saved", () => {
  it("puts Home in the spent form's place", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(String(input), init);
        const path = new URL(request.url).pathname;
        if (request.method === "PUT" && path === "/v1/company") {
          return Response.json(COMPANY);
        }
        return Response.json(routeBody(path));
      }),
    );
    globalThis.history.replaceState(null, "", "#/onboarding");
    const entries = globalThis.history.length;
    render(
      <Providers>
        <ManualCompanySetup />
      </Providers>,
    );
    for (const box of screen.getAllByRole("textbox")) {
      await user.type(box, "Acme");
    }
    await user.click(
      screen.getByRole("button", {
        name: en["settings.companyCreateWorkspace"],
      }),
    );

    await waitFor(() => expect(globalThis.location.hash).toBe("#/home"));
    expect(globalThis.history.length).toBe(entries);
  });
});
