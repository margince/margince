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
import { noteHistoryEntry } from "../../lib/historydepth";
import { meFixture } from "../../testing/mefixture";
import { ContactsScreen } from "./contacts";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const emptyPage = { data: [], page: { next_cursor: null, has_more: false } };

// Two companies share a name: the pick has to name which one, and a name the
// server resolved would have no way to.
const companies = [
  { id: "co-acme", display_name: "Acme GmbH" },
  { id: "co-acme-2", display_name: "Acme GmbH" },
];

const savedContact = () =>
  jsonResponse(
    { contact: { id: "p-new", full_name: "Dana Buyer", version: 1 } },
    201,
  );

// Answers the list screen's reads, searches companies by the typed name, and
// records the quick-capture write the form sends while More details is empty.
function stubQuickCaptureApi(
  answer: () => Response | Promise<Response> = savedContact,
) {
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
        return answer();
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

function renderContacts(startCreating = false) {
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

async function fillNewContact(user: ReturnType<typeof userEvent.setup>) {
  await user.type(await screen.findByLabelText("Full name *"), "Dana Buyer");
  await user.type(
    screen.getByLabelText("LinkedIn"),
    "https://www.linkedin.com/in/dana-buyer",
  );
}

async function openNewContact() {
  const user = userEvent.setup();
  renderContacts();
  await user.click(await screen.findByTestId("new-record"));
  await fillNewContact(user);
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
  it("offers one filled New contact in the head, and the vCard import behind ⋯", async () => {
    stubQuickCaptureApi();
    renderContacts();
    const create = await screen.findByTestId("new-record");
    expect(create).toHaveClass("btn-primary");
    expect(create).toHaveAccessibleName(/New contact/);
    expect(screen.queryByTestId("quick-capture")).toBeNull();
    expect(
      screen.getByRole("button", { name: englishCopy["list.headActions"] }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByText(englishCopy["vcardImport.action"]).length,
    ).toBeGreaterThan(0);
  });

  it("sends the first-run list's New contact to the create address", async () => {
    stubQuickCaptureApi();
    window.location.hash = "#/contacts";
    const user = userEvent.setup();
    renderContacts();
    const verb = await screen.findByRole("link", {
      name: englishCopy["create.contact"],
    });
    await user.click(verb);
    // The list's own dials ride along, so closing the form leaves the list as it was.
    expect(window.location.hash).toBe("#/contacts/new?sort=-created_at");
  });

  it("opens the form at the create address, its first box focused", async () => {
    stubQuickCaptureApi();
    renderContacts(true);
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["create.contact"],
    });
    expect(within(dialog).getByLabelText("Full name *")).toHaveFocus();
  });
});

describe("Open Contacts, when a spent key may have saved the contact", () => {
  const spentKey = () =>
    jsonResponse(
      {
        title: "Conflict",
        status: 409,
        code: "idempotency_key_conflict",
        detail:
          "this idempotency key was already used with a different request",
      },
      409,
    );

  const saveContact = (user: ReturnType<typeof userEvent.setup>) =>
    user.click(
      screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
    );

  const openList = () =>
    screen.findByRole("button", {
      name: englishCopy["contact.savedBefore.openList"],
    });

  const wholeList = "#/contacts?sort=-created_at";

  it("closes the form onto the whole list, its search dropped", async () => {
    stubQuickCaptureApi(spentKey);
    window.location.hash = "#/contacts?q=brandt";
    const user = await openNewContact();
    await saveContact(user);
    const search = screen.getByPlaceholderText(
      englishCopy["contacts.searchHint"],
    );
    expect(search).toHaveValue("brandt");

    await user.click(await openList());

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(window.location.hash).toBe(wholeList);
    expect(search).toHaveValue("");
  });

  it("puts the whole list in place of the create address, with the list just behind it", async () => {
    stubQuickCaptureApi(spentKey);
    window.history.replaceState(null, "", "#/contacts?q=brandt");
    noteHistoryEntry("start");
    window.history.pushState(null, "", "#/contacts/new?q=brandt");
    noteHistoryEntry("moved");
    const stepBack = vi.spyOn(window.history, "go");
    const depth = window.history.length;
    const user = userEvent.setup();
    renderContacts(true);
    await fillNewContact(user);
    await saveContact(user);

    await user.click(await openList());

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(stepBack).not.toHaveBeenCalled();
    expect(window.location.hash).toBe(wholeList);
    expect(window.history.length).toBe(depth);
  });

  it("is not offered while Create anyway saves", async () => {
    let release: (answer: Response) => void = () => undefined;
    let answered = 0;
    stubQuickCaptureApi(() =>
      answered++ === 0
        ? spentKey()
        : new Promise<Response>((resolve) => {
            release = resolve;
          }),
    );
    window.location.hash = "#/contacts";
    const user = await openNewContact();
    await saveContact(user);
    expect(await openList()).toBeEnabled();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contact.savedBefore.createAnyway"],
      }),
    );

    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: englishCopy["create.cancel"] }),
      ).toBeDisabled(),
    );
    expect(
      screen.queryByRole("button", {
        name: englishCopy["contact.savedBefore.openList"],
      }),
    ).toBeNull();
    release(savedContact());
    await waitFor(() => expect(window.location.hash).toBe("#/contacts/p-new"));
  });
});
