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
import type userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { companyContactsListKey } from "../lib/companycontacts.keys";
import { meFixture } from "../testing/mefixture";
import { steppedClock } from "../testing/steppedclock";
import { type HomeCompany, workEmailAddress } from "./contactformfields";
import { NewContactAction } from "./newcontact";

const NORDLICHT = {
  id: "7c4b2e90-1d3a-4f58-b6e2-9a0c5d8f1e23",
  display_name: "Nordlicht Logistik AG",
};

type Write = Readonly<{ path: string; body: unknown; key: string | null }>;

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const emptyPage = { data: [], page: { next_cursor: null, has_more: false } };
const created = { id: "p-new", full_name: "Dana Buyer", version: 1 };

// The address read answers as the server does: Nordlicht's domain covers its
// subdomains, and consumer mail never answers. Each contact write is recorded
// with its path and key, and answered as its endpoint answers.
function stubApi(
  createAnswer?: (path: string) => Response,
  addressAnswer?: () => Response,
  customFields: readonly unknown[] = [],
) {
  const writes: Write[] = [];
  const addressLookups: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      const path = url.pathname.replace(/^\/v1/, "");
      if (request.method === "POST") {
        writes.push({
          path,
          body: JSON.parse(await request.text()),
          key: request.headers.get("Idempotency-Key"),
        });
        if (createAnswer) return createAnswer(path);
        return json(
          path === "/contacts/quick-capture" ? { contact: created } : created,
          201,
        );
      }
      if (path === "/me") {
        return json(meFixture({ allow: { contact: ["read", "create"] } }));
      }
      if (path === "/companies/for-address") {
        const email = url.searchParams.get("email") ?? "";
        addressLookups.push(email);
        if (addressAnswer) return addressAnswer();
        return json(
          /@(.+\.)?nordlicht-logistik\.de$/.test(email)
            ? {
                company: {
                  company_id: NORDLICHT.id,
                  company_name: NORDLICHT.display_name,
                },
              }
            : {},
        );
      }
      if (path === "/custom-fields") {
        return json({ ...emptyPage, data: customFields });
      }
      if (path === "/companies") {
        const q = (url.searchParams.get("q") ?? "").toLowerCase();
        return json({
          ...emptyPage,
          data: NORDLICHT.display_name.toLowerCase().includes(q)
            ? [NORDLICHT]
            : [],
        });
      }
      return json(emptyPage);
    }),
  );
  return { writes, addressLookups };
}

function mount(company?: HomeCompany) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <NewContactAction company={company} />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return client;
}

async function openNewContact(withChannel = true) {
  const user = steppedClock();
  await user.click(screen.getByTestId("new-record"));
  await user.type(await screen.findByLabelText("Full name *"), "Dana Buyer");
  if (withChannel) {
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "https://www.linkedin.com/in/dana-buyer",
    );
  }
  return user;
}

async function typeWorkEmail(
  user: ReturnType<typeof userEvent.setup>,
  email: string,
) {
  await user.type(screen.getByRole("textbox", { name: "Email" }), email);
}

// An Idempotency-Key is a random UUID, as crypto.randomUUID draws one.
const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

const REGION = {
  id: "cf-region",
  object: "contact",
  label: "Region",
  slug: "region",
  type: "picklist",
  options: ["EMEA", "APAC"],
  status: "active",
  column_name: "cf_region",
  show_in_create: true,
  reportable: false,
  created_by: "human:u-1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const stale = (client: QueryClient, queryKey: readonly unknown[]) =>
  client.getQueryState(queryKey)?.isInvalidated;

const createContact = () =>
  screen.getByRole("button", { name: englishCopy["create.saveContact"] });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("New contact’s Company field", () => {
  it("sends the picked company by id", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact();

    await user.type(screen.getByRole("combobox", { name: "Company" }), "Nord");
    await user.click(
      await within(await screen.findByRole("listbox")).findByRole("option", {
        name: "Nordlicht Logistik AG",
      }),
    );
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.path).toBe("/contacts/quick-capture");
    expect(writes[0]?.body).toMatchObject({ company_id: NORDLICHT.id });
    expect(writes[0]?.body).not.toHaveProperty("company_name");
  });

  it("sends a typed name as a company to create", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact();

    await user.type(
      screen.getByRole("combobox", { name: "Company" }),
      "Brandt Automotive GmbH",
    );
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.body).toMatchObject({
      company_name: "Brandt Automotive GmbH",
    });
    expect(writes[0]?.body).not.toHaveProperty("company_id");
  });

  it("marks the companies list stale once the contact is created", async () => {
    const { writes } = stubApi();
    const client = mount();
    const companiesList = ["companies", {}];
    client.setQueryData(companiesList, emptyPage);
    const user = await openNewContact();

    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    await waitFor(() =>
      expect(client.getQueryState(companiesList)?.isInvalidated).toBe(true),
    );
  });

  it("picks the company that holds the Email box’s domain", async () => {
    const { writes, addressLookups } = stubApi();
    mount();
    const user = await openNewContact(false);

    await typeWorkEmail(user, "dana.buyer@eu.nordlicht-logistik.de");

    await waitFor(() =>
      expect(screen.getByRole("combobox", { name: "Company" })).toHaveValue(
        "Nordlicht Logistik AG",
      ),
    );
    expect(addressLookups.at(-1)).toBe("dana.buyer@eu.nordlicht-logistik.de");
    expect(
      screen.getByText(englishCopy["create.companyPrefilled"]),
    ).toBeInTheDocument();
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.body).toMatchObject({ company_id: NORDLICHT.id });
  });

  it("never prefills from consumer mail", async () => {
    const { writes, addressLookups } = stubApi();
    mount();
    const user = await openNewContact(false);

    await typeWorkEmail(user, "dana.buyer@gmail.com");
    await waitFor(() =>
      expect(addressLookups).toContain("dana.buyer@gmail.com"),
    );
    expect(screen.getByRole("combobox", { name: "Company" })).toHaveValue("");
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.body).not.toHaveProperty("company_id");
    expect(writes[0]?.body).not.toHaveProperty("company_name");
  });

  it("reads the Email box before the rows, and asks nothing for an address still being typed", () => {
    const row = (email: string) => ({
      emails: [{ email, email_type: "work" }],
    });

    expect(workEmailAddress(row("dana@"), {})).toBeUndefined();
    expect(
      workEmailAddress(row("dana@nordlicht-logistik"), {}),
    ).toBeUndefined();
    expect(workEmailAddress(row(" dana@nordlicht-logistik.de "), {})).toBe(
      "dana@nordlicht-logistik.de",
    );
    expect(
      workEmailAddress(row("row@brandt.example"), {
        email: "box@nordlicht-logistik.de",
      }),
    ).toBe("box@nordlicht-logistik.de");
  });

  it("prefills nothing and shows no error when the read is refused", async () => {
    const { writes, addressLookups } = stubApi(undefined, () =>
      json({ type: "about:blank", title: "Forbidden", status: 403 }, 403),
    );
    mount();
    const user = await openNewContact(false);

    await typeWorkEmail(user, "dana.buyer@nordlicht-logistik.de");
    await waitFor(() => expect(addressLookups).toHaveLength(1));
    expect(screen.getByRole("combobox", { name: "Company" })).toHaveValue("");
    expect(screen.queryByRole("alert")).toBeNull();
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.body).not.toHaveProperty("company_id");
    expect(screen.queryByText("Forbidden")).toBeNull();
  });

  it("never replaces a company the reader typed", async () => {
    const { writes, addressLookups } = stubApi();
    mount();
    const user = await openNewContact(false);

    await user.type(
      screen.getByRole("combobox", { name: "Company" }),
      "Brandt Automotive GmbH",
    );
    await typeWorkEmail(user, "dana.buyer@nordlicht-logistik.de");
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(addressLookups).toEqual([]);
    expect(writes[0]?.body).toMatchObject({
      company_name: "Brandt Automotive GmbH",
    });
    expect(writes[0]?.body).not.toHaveProperty("company_id");
  });
});

describe("where New contact sends the contact", () => {
  it("sends the boxes above More details as a quick capture, under a key", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact(false);
    await user.type(screen.getByLabelText("Job title"), "VP Finance");
    await typeWorkEmail(user, "dana@brandt.example");
    await user.type(screen.getByLabelText("Phone"), "+49 30 1234567");
    await user.type(
      screen.getByLabelText("LinkedIn"),
      " linkedin.com/in/dana-buyer?trk=feed ",
    );
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.path).toBe("/contacts/quick-capture");
    expect(writes[0]?.key).toMatch(UUID);
    expect(writes[0]?.body).toEqual({
      full_name: "Dana Buyer",
      title: "VP Finance",
      email: "dana@brandt.example",
      phone: "+49 30 1234567",
      profile_url: "https://linkedin.com/in/dana-buyer",
    });
  });

  it("sends the whole contact once More details holds a value, the boxes first", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact(false);
    await typeWorkEmail(user, "dana@brandt.example");
    await user.type(screen.getByLabelText("Phone"), "+49 30 1234567");
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "linkedin.com/in/dana-buyer",
    );
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await user.type(screen.getByLabelText("First name"), "Dana");
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(
      screen.getByLabelText("Email *"),
      "dana.private@example.test",
    );
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.path).toBe("/contacts");
    expect(writes[0]?.key).toMatch(UUID);
    expect(writes[0]?.body).toMatchObject({
      full_name: "Dana Buyer",
      first_name: "Dana",
      source: "manual",
      social: { linkedin: "https://linkedin.com/in/dana-buyer" },
      emails: [
        {
          email: "dana@brandt.example",
          email_type: "work",
          is_primary: true,
          position: 0,
        },
        {
          email: "dana.private@example.test",
          email_type: "work",
          is_primary: false,
          position: 1,
        },
      ],
      phones: [
        {
          phone: "+49 30 1234567",
          phone_type: "work",
          is_primary: true,
          position: 0,
        },
      ],
    });
  });

  it("sends one key for a double press, which answers the first record", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact();

    await user.dblClick(createContact());

    await waitFor(() => expect(writes.length).toBeGreaterThan(0));
    expect(new Set(writes.map((write) => write.key)).size).toBe(1);
    expect(writes[0]?.key).toMatch(UUID);
  });

  it("leaves a custom choice nobody made out of the quick capture", async () => {
    const { writes } = stubApi(undefined, undefined, [REGION]);
    mount();
    const user = await openNewContact();
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    expect(
      await screen.findByRole("combobox", { name: "Region" }),
    ).toBeVisible();

    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.path).toBe("/contacts/quick-capture");
  });

  it("sends a custom choice the reader made with the whole contact", async () => {
    const { writes } = stubApi(undefined, undefined, [REGION]);
    mount();
    const user = await openNewContact();
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await user.click(await screen.findByRole("combobox", { name: "Region" }));
    await user.click(await screen.findByRole("option", { name: "APAC" }));

    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.path).toBe("/contacts");
    expect(writes[0]?.body).toMatchObject({ cf_region: "APAC" });
  });

  it("says both the missing name and the missing channel on an empty submit", async () => {
    const { writes } = stubApi();
    mount();
    const user = steppedClock();
    await user.click(screen.getByTestId("new-record"));
    const fullName = await screen.findByLabelText("Full name *");

    await user.click(createContact());

    const group = screen.getByRole("group", {
      name: englishCopy["create.reachBy"],
    });
    expect(
      within(group).getByText(englishCopy["create.contactChannelRequired"]),
    ).toBeVisible();
    expect(fullName).toHaveAttribute("aria-invalid", "true");
    expect(fullName).toHaveFocus();
    expect(writes).toHaveLength(0);
  });

  it("asks for a way to reach them under the group, and sends nothing", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact(false);

    await user.click(createContact());

    const group = screen.getByRole("group", {
      name: englishCopy["create.reachBy"],
    });
    const sentence = englishCopy["create.contactChannelRequired"];
    expect(within(group).getByText(sentence)).toBeVisible();
    expect(
      screen.getByLabelText("LinkedIn").closest(".field"),
    ).not.toHaveTextContent(sentence);
    expect(document.activeElement).toBe(
      screen.getByRole("textbox", { name: "Email" }),
    );
    expect(document.activeElement).toHaveAccessibleDescription(
      expect.stringContaining(sentence),
    );
    expect(writes).toHaveLength(0);
  });
});

describe("when New contact’s key was spent by an earlier press", () => {
  const spent = (code: string) =>
    json(
      {
        title: "Conflict",
        status: 409,
        code,
        detail:
          "this idempotency key was already used with a different request",
      },
      409,
    );

  it.each(["idempotency_key_conflict", "idempotency_key_failed"])(
    "says the contact may exist instead of the server’s words (%s)",
    async (code) => {
      stubApi(() => spent(code));
      mount();
      const user = await openNewContact();

      await user.click(createContact());

      expect(
        await screen.findByText(englishCopy["contact.savedBefore.body"]),
      ).toBeInTheDocument();
      expect(screen.queryByText(/idempotency key/)).not.toBeInTheDocument();
    },
  );

  it("reads the contacts list again, so the saved contact can show there", async () => {
    stubApi(() => spent("idempotency_key_conflict"));
    const client = mount();
    client.setQueryData(["contacts", {}], emptyPage);
    const user = await openNewContact();

    await user.click(createContact());

    await screen.findByText(englishCopy["contact.savedBefore.body"]);
    expect(stale(client, ["contacts", {}])).toBe(true);
  });

  it("reads the company’s contacts again on the company’s page", async () => {
    stubApi(() => spent("idempotency_key_conflict"));
    window.location.hash = "#/companies/c-1";
    const listKey = companyContactsListKey("c-1");
    const client = mount({ id: "c-1", name: NORDLICHT.display_name, listKey });
    client.setQueryData([listKey, {}], emptyPage);
    const user = await openNewContact();

    await user.click(createContact());

    await screen.findByText(englishCopy["contact.savedBefore.body"]);
    expect(stale(client, [listKey, {}])).toBe(true);
  });

  it("closes the form and stays on the company's Contacts tab", async () => {
    stubApi(() => spent("idempotency_key_conflict"));
    window.location.hash = "#/companies/c-1/contacts";
    const listKey = companyContactsListKey("c-1");
    mount({ id: "c-1", name: NORDLICHT.display_name, listKey });
    const user = await openNewContact();
    await user.click(createContact());

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["contact.savedBefore.openList"],
      }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(window.location.hash).toBe("#/companies/c-1/contacts");
  });

  it("creates anyway under a new key only when asked", async () => {
    let answered = 0;
    const { writes } = stubApi((path) =>
      answered++ === 0
        ? spent("idempotency_key_conflict")
        : json(
            path === "/contacts/quick-capture" ? { contact: created } : created,
            201,
          ),
    );
    window.location.hash = "#/contacts";
    mount();
    const user = await openNewContact();
    await user.click(createContact());

    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["contact.savedBefore.createAnyway"],
      }),
    );

    await waitFor(() => expect(window.location.hash).toBe("#/contacts/p-new"));
    expect(writes).toHaveLength(2);
    expect(writes[1]?.body).toEqual(writes[0]?.body);
    expect(writes[1]?.key).toMatch(UUID);
    expect(writes[1]?.key).not.toBe(writes[0]?.key);
  });

  it("asks again when Create anyway meets a spent key, under a new key each press", async () => {
    let answered = 0;
    const { writes } = stubApi((path) =>
      answered++ < 2
        ? spent("idempotency_key_conflict")
        : json(
            path === "/contacts/quick-capture" ? { contact: created } : created,
            201,
          ),
    );
    window.location.hash = "#/contacts";
    mount();
    const user = await openNewContact();
    await user.click(createContact());
    const createAnyway = () =>
      screen.findByRole("button", {
        name: englishCopy["contact.savedBefore.createAnyway"],
      });

    await user.click(await createAnyway());
    await waitFor(() => expect(writes).toHaveLength(2));
    await user.click(await createAnyway());

    await waitFor(() => expect(window.location.hash).toBe("#/contacts/p-new"));
    const keys = writes.map((write) => write.key);
    expect(keys).toHaveLength(3);
    for (const key of keys) expect(key).toMatch(UUID);
    expect(new Set(keys).size).toBe(3);
  });
});

describe("after New contact saves", () => {
  it("opens the new contact from the list", async () => {
    stubApi();
    window.location.hash = "#/contacts";
    mount();
    const user = await openNewContact();

    await user.click(createContact());

    await waitFor(() => expect(window.location.hash).toBe("#/contacts/p-new"));
  });

  it("keeps the form for the next contact, emptied, and names the saved one", async () => {
    const { writes } = stubApi();
    window.location.hash = "#/contacts";
    mount();
    const user = await openNewContact();

    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveAnother"] }),
    );

    expect(await screen.findByText("Dana Buyer added")).toBeInTheDocument();
    const fullName = screen.getByLabelText("Full name *");
    await waitFor(() => expect(fullName).toHaveValue(""));
    expect(fullName).toHaveFocus();
    expect(screen.getByLabelText("LinkedIn")).toHaveValue("");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(window.location.hash).toBe("#/contacts");
    expect(writes).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Open" }));
    expect(window.location.hash).toBe("#/contacts/p-new");
  });

  it("sends the next contact under a key of its own", async () => {
    const { writes } = stubApi();
    mount();
    const user = await openNewContact();
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveAnother"] }),
    );
    await screen.findByText("Dana Buyer added");

    await user.type(screen.getByLabelText("Full name *"), "Otto Fischer");
    await typeWorkEmail(user, "otto@example.test");
    await user.click(
      screen.getByRole("button", { name: englishCopy["create.saveAnother"] }),
    );

    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[1]?.body).toMatchObject({ full_name: "Otto Fischer" });
    expect(writes[1]?.key).not.toBe(writes[0]?.key);
  });
});

describe("New contact’s head", () => {
  it("draws the contact being typed once they have a name", async () => {
    stubApi();
    mount();
    const user = steppedClock();
    await user.click(screen.getByTestId("new-record"));
    const dialog = await screen.findByRole("dialog");
    const head = () => dialog.querySelector(".newcontact-identity");
    await user.type(screen.getByLabelText("Job title"), "VP Finance");
    expect(head()).toBeNull();

    await user.type(screen.getByLabelText("Full name *"), "Dana Buyer");
    await user.type(
      screen.getByRole("combobox", { name: "Company" }),
      "Brandt Automotive GmbH",
    );

    expect(head()).toHaveTextContent(
      "DBDana BuyerVP Finance · Brandt Automotive GmbH",
    );
    expect(head()?.querySelector(".avatar")).toHaveAttribute(
      "data-tone",
      "stone",
    );
  });
});

describe("New contact on a company's page", () => {
  const nordlicht = {
    id: "c-1",
    name: NORDLICHT.display_name,
    listKey: companyContactsListKey("c-1"),
  };

  it("names the company, keeps the reader on it, and names the new contact", async () => {
    const { writes } = stubApi();
    window.location.hash = "#/companies/c-1";
    mount(nordlicht);
    const user = steppedClock();
    expect(screen.getByTestId("new-record")).toHaveAccessibleName(
      englishCopy["create.contact"],
    );
    await user.click(screen.getByTestId("new-record"));

    expect(
      await screen.findByRole("dialog", {
        name: "New contact at Nordlicht Logistik AG",
      }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "Company" })).toBeNull();
    await user.type(screen.getByLabelText("Full name *"), "Dana Buyer");
    expect(document.querySelector(".newcontact-identity")).toHaveTextContent(
      "Nordlicht Logistik AG",
    );
    await user.type(
      screen.getByLabelText("LinkedIn"),
      "https://www.linkedin.com/in/dana-buyer",
    );
    await user.click(createContact());

    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]?.body).toMatchObject({ company_id: "c-1" });
    expect(await screen.findByText("Dana Buyer added")).toBeTruthy();
    expect(window.location.hash).toBe("#/companies/c-1");
    await user.click(screen.getByRole("button", { name: "Open" }));
    expect(window.location.hash).toBe("#/contacts/p-new");
  });

  it("refreshes the company's own page, whose counts include the new contact", async () => {
    stubApi();
    window.location.hash = "#/companies/c-1";
    const client = mount(nordlicht);
    client.setQueryData(["company360", "c-1"], {});
    client.setQueryData(["company360", "c-2"], {});
    const user = await openNewContact();

    await user.click(createContact());

    await screen.findByText("Dana Buyer added");
    expect(stale(client, ["company360", "c-1"])).toBe(true);
    expect(stale(client, ["company360", "c-2"])).toBe(false);
  });
});

describe("New contact filed under a company from the contacts list", () => {
  it("refreshes the page of the company the contact now works for", async () => {
    const employer = {
      company_id: NORDLICHT.id,
      company_name: NORDLICHT.display_name,
    };
    const { writes } = stubApi(() =>
      json({ contact: { ...created, employer } }, 201),
    );
    window.location.hash = "#/contacts";
    const client = mount();
    client.setQueryData(["company360", NORDLICHT.id], {});
    const user = await openNewContact();
    await user.type(screen.getByRole("combobox", { name: "Company" }), "Nord");
    await user.click(
      await within(await screen.findByRole("listbox")).findByRole("option", {
        name: NORDLICHT.display_name,
      }),
    );

    await user.click(createContact());

    await waitFor(() =>
      expect(stale(client, ["company360", NORDLICHT.id])).toBe(true),
    );
    expect(writes[0]?.path).toBe("/contacts/quick-capture");
  });
});
