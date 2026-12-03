// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { draftButton, pressDraft } from "../../testing/composedraft.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

// A first message started from a deal is drafted for the contact in To, about
// that deal. A contact at the deal's company drafts on the company route. A
// contact seated on the deal drafts on their own. An address that is neither
// is named before any press.

type Sent = { key: string; body: unknown };

function jsonResponse(body: unknown) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

const DRAFT = {
  subject: "Documents for the renewal",
  body: "Hello Annabelle,\n\na reminder about the documents.",
  generated_by: "model",
  ai_generated: true,
};

type Deal = Readonly<{ company_id: string | null; status: string }>;

function stubDeal(
  deal: Deal,
  seats: readonly string[] = [],
  sectionsOmitted: readonly string[] = [],
) {
  const sent: Sent[] = [];
  const routes: Record<string, unknown> = {
    "GET /deals/d-1": { id: "d-1", name: "Renewal", ...deal },
    "GET /companies/co-1/360": {
      company: { id: "co-1", display_name: "Akeneo" },
      contacts: {
        data: [
          {
            contact_id: "c-1",
            primary_email: "annabelle@akeneo.example",
            attachable: true,
          },
        ],
      },
    },
    "GET /deals/d-1/coverage": {
      sections_omitted: sectionsOmitted,
      stakeholders: seats.map((id) => ({ contact_id: id, contact_name: id })),
    },
    "GET /contacts/c-2": {
      id: "c-2",
      primary_email: "ben@partner.example",
      emails: [],
    },
    "POST /companies/co-1/draft-email": DRAFT,
    "POST /contacts/c-2/draft-email": DRAFT,
    "GET /consent-purposes": { data: [] },
    "GET /voice-profiles": { data: [] },
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      const key = `${method} ${url.pathname.replace(/^\/v1/, "")}`;
      const body =
        method === "GET"
          ? null
          : await (request ? request.clone().json() : null);
      sent.push({ key, body });
      if (isPreviewDoor(url.pathname)) {
        return jsonResponse(allowedPreview(previewedAddresses(body)));
      }
      return jsonResponse(routes[key] ?? {});
    }),
  );
  return sent;
}

function renderDealComposer(recordAddress: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ComposeWindow
          intent="Reminder about the documents"
          entityType="deal"
          entityId="d-1"
          recordAddress={recordAddress}
          open
          onClose={vi.fn()}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

function draftCall(sent: readonly Sent[]) {
  return sent.find((call) => call.key.endsWith("/draft-email"));
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("drafting a first message from a deal", () => {
  it("drafts on the deal's company for a contact who works there", async () => {
    const user = userEvent.setup();
    const sent = stubDeal({ company_id: "co-1", status: "open" });
    renderDealComposer("annabelle@akeneo.example");

    await pressDraft(user);

    await screen.findByDisplayValue("Documents for the renewal");
    expect(draftCall(sent)).toMatchObject({
      key: "POST /companies/co-1/draft-email",
      body: {
        contact_id: "c-1",
        deal_id: "d-1",
        intent: "Reminder about the documents",
      },
    });
  });

  it("drafts on the contact for a seat who works elsewhere", async () => {
    const user = userEvent.setup();
    const sent = stubDeal({ company_id: null, status: "open" }, ["c-2"]);
    renderDealComposer("ben@partner.example");

    await pressDraft(user);

    await screen.findByDisplayValue("Documents for the renewal");
    expect(draftCall(sent)).toMatchObject({
      key: "POST /contacts/c-2/draft-email",
      body: { deal_id: "d-1" },
    });
  });

  it("drafts without the deal once the deal is closed", async () => {
    const user = userEvent.setup();
    const sent = stubDeal({ company_id: "co-1", status: "won" });
    renderDealComposer("annabelle@akeneo.example");

    await pressDraft(user);

    await screen.findByDisplayValue("Documents for the renewal");
    const call = draftCall(sent);
    expect(call?.key).toBe("POST /companies/co-1/draft-email");
    expect(call?.body).not.toHaveProperty("deal_id");
  });

  it("names the missing contact before any press for an unknown address", async () => {
    const sent = stubDeal({ company_id: "co-1", status: "open" }, ["c-2"]);
    renderDealComposer("stranger@elsewhere.example");

    expect(
      await screen.findByText(en["compose.dealDraftNeedsRecipient"]),
    ).toBeTruthy();
    await waitFor(() =>
      expect(sent.some((call) => call.key === "GET /contacts/c-2")).toBe(true),
    );
    expect(draftButton().hasAttribute("disabled")).toBe(true);
    expect(draftCall(sent)).toBeUndefined();
  });

  it("does not say the deal has no contacts when its seats are withheld", async () => {
    const sent = stubDeal(
      { company_id: null, status: "open" },
      [],
      ["stakeholders"],
    );
    renderDealComposer("ben@partner.example");

    expect(
      await screen.findByText(en["compose.dealDraftNeedsRecipient"]),
    ).toBeTruthy();
    await waitFor(() =>
      expect(sent.some((call) => call.key === "GET /deals/d-1/coverage")).toBe(
        true,
      ),
    );
    // The coverage answer lands after its request; the wait covers it.
    await expect(
      screen.findByText(en["compose.noDealRecipient"], {}, { timeout: 1000 }),
    ).rejects.toThrow();
  });
});
