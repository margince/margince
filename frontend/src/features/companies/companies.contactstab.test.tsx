// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { companyBackstop } from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { CompanyScreen } from "./companies";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.location.hash = "";
});

describe("CompanyScreen: the Contacts tab", () => {
  it("gives the coverage band and the vCard import different keys", async () => {
    const errors = vi.spyOn(console, "error");
    stubFetch(async (url) =>
      new URL(url).pathname.endsWith("/coverage")
        ? new Response(null, { status: 500 })
        : companyBackstop(url),
    );
    window.location.hash = "#/companies/o-1/contacts";
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    // The import is offered to a reader who may write the company and its contacts.
    client.setQueryData(
      ["me"],
      meFixture({
        allow: {
          company: ["read", "update"],
          contact: ["read", "create", "update"],
        },
      }),
    );
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <CompanyScreen id="o-1" />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(await screen.findByTestId("coverage-band")).toBeTruthy();
    await user.click(await screen.findByTestId("vcard-import"));
    expect(await screen.findByTestId("vcard-import-company")).toBeTruthy();

    expect(
      errors.mock.calls.filter(([message]) =>
        String(message).includes("same key"),
      ),
    ).toEqual([]);
  });
});
