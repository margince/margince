// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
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

// An Idempotency-Key is a random UUID, as crypto.randomUUID draws one.
const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

const emptyPage = { data: [], page: { next_cursor: null, has_more: false } };

function leadHolds(details: Record<string, unknown>) {
  return jsonResponse(
    {
      type: "https://errors.gradion.com/lead_holds_email",
      title: "Conflict",
      status: 409,
      code: "lead_holds_email",
      detail: "a live record with this key already exists",
      details,
    },
    409,
  );
}

// Answers the first write with the lead-held refusal and any write that names
// the leads to convert with the created contact. Records each body and key.
function stubWrites(path: string, details: Record<string, unknown>) {
  const posted: Record<string, unknown>[] = [];
  const keys: (string | null)[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      if (request.method === "POST" && url.pathname.endsWith(path)) {
        const body = JSON.parse(await request.text());
        posted.push(body);
        keys.push(request.headers.get("Idempotency-Key"));
        if (!body.convert_lead_ids) return leadHolds(details);
        const contact = { id: "p-new", full_name: "Dana Buyer", version: 1 };
        return jsonResponse(
          path === "/quick-capture" ? { contact } : contact,
          201,
        );
      }
      if (url.pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({ allow: { contact: ["read", "create"] } }),
        );
      }
      return jsonResponse(emptyPage);
    }),
  );
  return { posted, keys };
}

// Fills New contact and saves it: the quick path with only the boxes up front,
// the full path once More details holds a last name.
async function submit(path: "quick" | "full") {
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
  await user.type(screen.getByLabelText("Email"), "dana@example.test");
  if (path === "full") {
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await user.type(screen.getByLabelText("Last name"), "Buyer");
  }
  await user.click(
    screen.getByRole("button", { name: englishCopy["create.saveContact"] }),
  );
  await screen.findByText(englishCopy["contact.leadHeld.title"]);
  return user;
}

describe("a contact form over a live lead", () => {
  it("the full form converts the lead by sending it again under a new key", async () => {
    const { posted, keys } = stubWrites("/contacts", {
      existing_id: "lead-1",
      lead_ids: ["lead-1"],
      convertible: true,
      field: "emails",
    });
    const user = await submit("full");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contact.leadHeld.convert"],
      }),
    );
    await waitFor(() => expect(posted).toHaveLength(2));
    expect(posted[1]).toMatchObject({
      full_name: "Dana Buyer",
      convert_lead_ids: ["lead-1"],
    });
    expect(posted[0]).not.toHaveProperty("convert_lead_ids");
    expect(keys[0]).toMatch(UUID);
    expect(keys[1]).toMatch(UUID);
    expect(keys[1]).not.toBe(keys[0]);
  });

  it("the quick form converts the lead by sending it again under a new key", async () => {
    const { posted, keys } = stubWrites("/quick-capture", {
      existing_id: "lead-2",
      lead_ids: ["lead-2"],
      convertible: true,
      field: "email",
    });
    const user = await submit("quick");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contact.leadHeld.convert"],
      }),
    );
    await waitFor(() => expect(posted).toHaveLength(2));
    expect(posted[1]).toMatchObject({
      full_name: "Dana Buyer",
      email: "dana@example.test",
      convert_lead_ids: ["lead-2"],
    });
    expect(keys[0]).toMatch(UUID);
    expect(keys[1]).toMatch(UUID);
    expect(keys[1]).not.toBe(keys[0]);
  });

  it("opens the lead instead of offering a convert the reader may not make", async () => {
    stubWrites("/contacts", {
      existing_id: "lead-3",
      lead_ids: ["lead-3"],
      convertible: false,
      field: "emails",
    });
    const user = await submit("full");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["contact.leadHeld.convert"],
      }),
    ).toBeNull();
    expect(
      screen.getByText(englishCopy["contact.leadHeld.noConvert"]),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["dedupe.viewExisting"],
      }),
    ).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contact.leadHeld.open"],
      }),
    );
    expect(window.location.hash).toBe("#/leads/lead-3");
  });

  it("names no lead the reader cannot open", async () => {
    stubWrites("/contacts", {});
    await submit("full");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["contact.leadHeld.open"],
      }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["contact.leadHeld.convert"],
      }),
    ).toBeNull();
  });
});
