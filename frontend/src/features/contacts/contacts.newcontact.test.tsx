// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { ContactsScreen } from "./contacts";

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

const emptyPage = { data: [], page: { next_cursor: null, has_more: false } };

// Two companies share a name on purpose: the pick has to name WHICH one, and a
// name the server resolved would have no way to.
const companies = [
  { id: "co-acme", display_name: "Acme GmbH" },
  { id: "co-acme-2", display_name: "Acme GmbH" },
];

// Answers the list screen's reads, searches companies by the typed name, and
// records the quick-capture write the form sends while More details is empty.
function stubQuickCaptureApi() {
  const posted: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      if (
        request.method === "POST" &&
        url.pathname.endsWith("/quick-capture")
      ) {
        posted.push(JSON.parse(await request.text()));
        return jsonResponse(
          { contact: { id: "p-new", full_name: "Dana Buyer", version: 1 } },
          201,
        );
      }
      if (url.pathname.endsWith("/companies")) {
        const q = (url.searchParams.get("q") ?? "").toLowerCase();
        return jsonResponse({
          data: companies.filter((company) =>
            company.display_name.toLowerCase().includes(q),
          ),
          page: { next_cursor: null, has_more: false },
        });
      }
      if (url.pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({ allow: { contact: ["read", "create"] } }),
        );
      }
      return jsonResponse(emptyPage);
    }),
  );
  return posted;
}

async function openNewContact() {
  const user = userEvent.setup();
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ContactsScreen />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await user.click(screen.getByTestId("new-record"));
  await user.type(screen.getByLabelText("Full name *"), "Dana Buyer");
  await user.type(
    screen.getByLabelText("LinkedIn"),
    "https://www.linkedin.com/in/dana-buyer",
  );
  return user;
}

describe("New contact's company box", () => {
  it("attaches the existing company the reader picks, by id", async () => {
    const posted = stubQuickCaptureApi();
    const user = await openNewContact();

    const box = screen.getByRole("combobox", { name: "Company" });
    await user.type(box, "Acme");
    const offers = await within(
      await screen.findByRole("listbox"),
    ).findAllByRole("option", { name: "Acme GmbH" });
    await user.click(offers[1]);

    expect(box).toHaveValue("Acme GmbH");
    expect(screen.getByText(englishCopy["create.companyPicked"])).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      full_name: "Dana Buyer",
      company_id: "co-acme-2",
    });
    expect(posted[0]).not.toHaveProperty("company_name");
  });

  it("creates a company from a name nobody picked", async () => {
    const posted = stubQuickCaptureApi();
    const user = await openNewContact();

    await user.type(
      screen.getByRole("combobox", { name: "Company" }),
      "Nordwand AG",
    );
    expect(screen.getByText(englishCopy["create.companyNew"])).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({ company_name: "Nordwand AG" });
    expect(posted[0]).not.toHaveProperty("company_id");
  });

  it("drops the picked company once the reader edits its name", async () => {
    const posted = stubQuickCaptureApi();
    const user = await openNewContact();

    const box = screen.getByRole("combobox", { name: "Company" });
    await user.type(box, "Acme");
    const [first] = await within(
      await screen.findByRole("listbox"),
    ).findAllByRole("option", { name: "Acme GmbH" });
    await user.click(first);
    await user.type(box, " Holding");
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({ company_name: "Acme GmbH Holding" });
    expect(posted[0]).not.toHaveProperty("company_id");
  });
});

describe("The Contacts list's create", () => {
  function renderList(startCreating = false) {
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <ContactsScreen startCreating={startCreating} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }

  it("offers one filled New contact in the head, beside the vCard import", async () => {
    stubQuickCaptureApi();
    renderList();
    const create = await screen.findByTestId("new-record");
    expect(create).toHaveClass("btn-primary");
    expect(create).toHaveAccessibleName(/New contact/);
    expect(screen.queryByTestId("quick-capture")).toBeNull();
    expect(
      screen.getAllByText(englishCopy["vcardImport.action"]).length,
    ).toBeGreaterThan(0);
  });

  it("opens the head's form from the first-run list's New contact", async () => {
    stubQuickCaptureApi();
    const user = userEvent.setup();
    renderList();
    const head = await screen.findByTestId("new-record");
    const name = englishCopy["create.contact"];
    await waitFor(() =>
      expect(screen.getAllByRole("button", { name })).toHaveLength(2),
    );
    const verb = screen
      .getAllByRole("button", { name })
      .find((button) => button !== head);
    if (!verb) throw new Error("the first-run list offers no New contact");
    await user.click(verb);
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["create.contact"],
    });
    expect(within(dialog).getByLabelText("Full name *")).toHaveFocus();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });

  it("opens the form at the create address, its first box focused", async () => {
    stubQuickCaptureApi();
    renderList(true);
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["create.contact"],
    });
    expect(within(dialog).getByLabelText("Full name *")).toHaveFocus();
  });
});
