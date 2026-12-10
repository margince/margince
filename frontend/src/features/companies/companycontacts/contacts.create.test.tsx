// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../../i18n";
import { en } from "../../../i18n/en";
import { meFixture } from "../../../testing/mefixture";
import { resizableWindow } from "../../../testing/phonerow.testkit";
import { CompanyContactsList } from "./contacts";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Records every write, and answers the company's contact list and the session.
function stubApi(vcardReport?: unknown) {
  const writes: { path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request | string) => {
      if (typeof request === "string") {
        return jsonResponse(vcardReport);
      }
      const url = new URL(request.url);
      if (request.method === "POST") {
        writes.push({
          path: url.pathname,
          body: JSON.parse(await request.text()),
        });
        const contact = { id: "p-new", full_name: "Dana Buyer", version: 1 };
        return jsonResponse(
          url.pathname.endsWith("/quick-capture") ? { contact } : contact,
          201,
        );
      }
      if (url.pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({ allow: { contact: ["read", "create"] } }),
        );
      }
      return jsonResponse({
        data: [],
        page: { next_cursor: null, has_more: false },
      });
    }),
  );
  return writes;
}

const VCARD = new File(
  ["BEGIN:VCARD\nVERSION:3.0\nFN:Ada Lovelace\nEND:VCARD"],
  "cards.vcf",
  { type: "text/vcard" },
);

function providers(ui: ReactNode, client: QueryClient) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>
  );
}

function newClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

const acme = { companyName: "Acme GmbH" };

describe("Creating a contact from a company's Contacts tab", () => {
  it("offers one create, titled with the company, and files the contact under it", async () => {
    const writes = stubApi();
    render(
      providers(
        <CompanyContactsList companyId="co-acme" newContact={acme} />,
        newClient(),
      ),
    );
    const user = userEvent.setup();

    expect(screen.getAllByTestId("new-record")).toHaveLength(1);
    await user.click(screen.getByTestId("new-record"));
    expect(
      await screen.findByRole("dialog", { name: "New contact at Acme GmbH" }),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText("Full name *"), "Dana Buyer");
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "https://www.linkedin.com/in/dana-buyer",
    );
    expect(screen.queryByRole("combobox", { name: "Company" })).toBeNull();
    await user.click(
      screen.getByRole("button", { name: en["create.saveContact"] }),
    );

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toMatchObject({
      path: expect.stringMatching(/\/contacts\/quick-capture$/),
      body: { full_name: "Dana Buyer", company_id: "co-acme" },
    });
    expect(writes[0]?.body).not.toHaveProperty("company_name");
  });

  it("opens the vCard import in place, filing each new contact under the company", async () => {
    stubApi();
    const user = userEvent.setup();
    const client = newClient();
    // The import writes or updates a contact, so the seat holds both grants.
    client.setQueryData(
      ["me"],
      meFixture({ allow: { contact: ["read", "create", "update"] } }),
    );
    render(
      providers(
        <CompanyContactsList companyId="co-acme" newContact={acme} />,
        client,
      ),
    );

    window.location.hash = "#/companies/co-acme/contacts";
    await user.click(screen.getByTestId("vcard-import"));

    expect(
      await screen.findByTestId("vcard-import-company"),
    ).toBeInTheDocument();
    expect(window.location.hash).toBe("#/companies/co-acme/contacts");
  });

  it("keeps the import's report when the window narrows past its head verbs", async () => {
    const width = resizableWindow(1200);
    stubApi({
      results: [{ index: 0, full_name: "Ada Lovelace", outcome: "created" }],
      staged_for_review: 0,
    });
    const user = userEvent.setup();
    const client = newClient();
    client.setQueryData(
      ["me"],
      meFixture({ allow: { contact: ["read", "create", "update"] } }),
    );
    render(
      providers(
        <CompanyContactsList companyId="co-acme" newContact={acme} />,
        client,
      ),
    );
    await user.click(screen.getByTestId("vcard-import"));
    const field = await screen.findByTestId("vcard-import-file");
    const input = field.querySelector("input[type=file]");
    if (!(input instanceof HTMLInputElement)) {
      throw new Error("the drawer rendered no file input");
    }
    await user.upload(input, VCARD);
    const report = await screen.findByTestId("vcard-import-report");

    act(() => width.resize(1000));

    expect(screen.getByTestId("vcard-import-report")).toBe(report);
  });

  it("files a contact with more details under the company, by id", async () => {
    const writes = stubApi();
    render(
      providers(
        <CompanyContactsList companyId="co-acme" newContact={acme} />,
        newClient(),
      ),
    );
    const user = userEvent.setup();

    await user.click(screen.getByTestId("new-record"));
    await user.type(await screen.findByLabelText("Full name *"), "Dana Buyer");
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "https://www.linkedin.com/in/dana-buyer",
    );
    await user.click(screen.getByText(en["create.moreDetails"]));
    await user.type(screen.getByLabelText("Last name"), "Buyer");
    await user.click(
      screen.getByRole("button", { name: en["create.saveContact"] }),
    );

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toMatchObject({
      path: expect.stringMatching(/\/contacts$/),
      body: { full_name: "Dana Buyer", company_id: "co-acme" },
    });
    expect(writes[0]?.body).not.toHaveProperty("company_name");
  });

  it("offers no create to a reader who may not write the company", () => {
    stubApi();
    render(providers(<CompanyContactsList companyId="co-acme" />, newClient()));
    expect(screen.queryByTestId("new-record")).toBeNull();
  });

  it("closes an open form when the reader moves to another company", async () => {
    const writes = stubApi();
    const client = newClient();
    const { rerender } = render(
      providers(
        <CompanyContactsList companyId="co-acme" newContact={acme} />,
        client,
      ),
    );
    const user = userEvent.setup();
    await user.click(screen.getByTestId("new-record"));
    await user.type(await screen.findByLabelText("Full name *"), "Dana Buyer");
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "https://www.linkedin.com/in/dana-buyer",
    );

    rerender(
      providers(
        <CompanyContactsList
          companyId="co-other"
          newContact={{ companyName: "Other AG" }}
        />,
        client,
      ),
    );
    // The form the reader opened on the first company closes with it.
    await waitFor(() =>
      expect(screen.queryByLabelText("Full name *")).toBeNull(),
    );
    expect(writes).toHaveLength(0);
  });
});
