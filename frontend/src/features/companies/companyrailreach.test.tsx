/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  QueryClient,
  QueryClientProvider,
  useQuery,
} from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture, READS_RECORDS } from "../../testing/mefixture";
import { CompanyRail } from "./companyrail";
import { company, jsonResponse, stub } from "./companyrail.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type CompanyFact = components["schemas"]["CompanyFact"];

const bare = { ...company, phone: undefined, email: undefined, version: 4 };

function fact(
  field: CompanyFact["field"],
  value: string,
  more: Partial<CompanyFact> = {},
): CompanyFact {
  return {
    id: `${field}-${value}`,
    category: "company",
    field,
    value,
    value_key: value,
    source: "site_read",
    captured_by: "agent:site-reader",
    updated_at: "2026-06-01T08:00:00Z",
    confidence: 0.9,
    ...more,
  };
}

const offer = (value: string) =>
  en["co.reach.useValue"].replace("{value}", value);

function renderReach(
  record: components["schemas"]["Company"],
  facts: CompanyFact[],
  overrides: Parameters<typeof stub>[0] = {},
) {
  stub({
    "/facts": () => jsonResponse({ data: facts }),
    ...overrides,
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <CompanyRail company={record} loading={false} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { settled: () => waitFor(() => expect(client.isFetching()).toBe(0)) };
}

// The rail over the record read, so a write's refetch reaches its props.
function ReadRail() {
  const read = useQuery({
    queryKey: ["company", "o-1"],
    queryFn: async () => {
      const response = await fetch(
        new Request("https://app.test/v1/companies/o-1"),
      );
      return (await response.json()) as components["schemas"]["Company"];
    },
  });
  return read.data ? <CompanyRail company={read.data} loading={false} /> : null;
}

describe("a phone or email read from their website", () => {
  it("is offered for each empty field, confirmed before confident", async () => {
    renderReach(bare, [
      fact("phone", "+49 30 1111", { confidence: 0.95 }),
      fact("phone", "+49 30 2222", {
        confidence: 0.6,
        verified_at: "2026-06-02T08:00:00Z",
      }),
      fact("contact_email", "low@brandt.example", { confidence: 0.4 }),
      fact("contact_email", "high@brandt.example", { confidence: 0.8 }),
    ]);

    expect(
      await screen.findByRole("button", { name: offer("+49 30 2222") }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: offer("high@brandt.example") }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: offer("+49 30 1111") }),
    ).toBeNull();
    expect(screen.getByText(en["co.reach.fromSite"])).toBeTruthy();
  });

  it("is not offered for a filled field or from a suspect fact", async () => {
    renderReach({ ...bare, phone: "+49 89 1" }, [
      fact("phone", "+49 30 1111"),
      fact("contact_email", "not an address", {
        suspect_reason: "not_an_email",
      }),
      fact("contact_email", "info@brandt.example"),
    ]);

    await screen.findByRole("button", { name: offer("info@brandt.example") });
    expect(
      screen.queryByRole("button", { name: offer("+49 30 1111") }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: offer("not an address") }),
    ).toBeNull();
  });

  it.each([
    [
      "a reader who may not edit",
      { ...bare, writable: false },
      {
        "/me": () =>
          jsonResponse(
            meFixture({ allow: { ...READS_RECORDS, company: ["read"] } }),
          ),
      },
    ],
    [
      "an archived account",
      { ...bare, archived_at: "2026-06-03T08:00:00Z" },
      {},
    ],
  ])("is not offered to %s", async (_, record, overrides) => {
    const page = renderReach(record, [fact("phone", "+49 30 1111")], overrides);

    await page.settled();
    expect(
      screen.queryByRole("button", { name: offer("+49 30 1111") }),
    ).toBeNull();
  });

  it("reads no facts when both fields are filled", async () => {
    let reads = 0;
    const page = renderReach(company, [], {
      "/facts": () => {
        reads += 1;
        return jsonResponse({ data: [] });
      },
    });

    await screen.findByRole("button", {
      name: en["record.details.editSection"].replace(
        "{section}",
        en["record.reach.label"],
      ),
    });
    await page.settled();
    expect(reads).toBe(0);
  });

  it("shows nothing when the facts cannot be read", async () => {
    const page = renderReach(bare, [], {
      "/facts": () => jsonResponse({ code: "internal" }, 500),
    });

    await screen.findByRole("button", { name: en["field.addPhone"] });
    await page.settled();
    expect(screen.queryByText(en["co.reach.fromSite"])).toBeNull();
  });

  it("writes the company field on a press, pinned to the row's version", async () => {
    const user = userEvent.setup();
    const writes: { ifMatch: string | null; body: unknown }[] = [];
    renderReach(bare, [fact("phone", "+49 30 1111")], {
      "/companies/o-1": async (request) => {
        if (request.method === "PATCH") {
          writes.push({
            ifMatch: request.headers.get("if-match"),
            body: await request.json(),
          });
        }
        return jsonResponse(bare);
      },
    });

    const use = await screen.findByRole("button", {
      name: offer("+49 30 1111"),
    });
    expect(writes).toEqual([]);
    await user.click(use);

    await waitFor(() =>
      expect(writes).toEqual([
        { ifMatch: "4", body: { phone: "+49 30 1111" } },
      ]),
    );
  });

  it("keeps the keyboard in the section once the offer is used", async () => {
    const user = userEvent.setup();
    let held = bare;
    stub({
      "/facts": () => jsonResponse({ data: [fact("phone", "+49 30 1111")] }),
      "/companies/o-1": (request) => {
        if (request.method === "PATCH") {
          held = { ...bare, phone: "+49 30 1111", version: 5 };
        }
        return jsonResponse(held);
      },
    });
    rtlRender(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ReadRail />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    const use = await screen.findByRole("button", {
      name: offer("+49 30 1111"),
    });
    use.focus();
    await user.keyboard("{Enter}");

    await waitFor(() => expect(use.isConnected).toBe(false));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("button", {
          name: en["record.details.editSection"].replace(
            "{section}",
            en["record.reach.label"],
          ),
        }),
      ),
    );
  });

  it("says why when the write fails, and keeps the offer", async () => {
    const user = userEvent.setup();
    renderReach(bare, [fact("contact_email", "info@brandt.example")], {
      "/companies/o-1": () =>
        jsonResponse({ code: "internal", title: "Server error" }, 500),
    });

    await user.click(
      await screen.findByRole("button", {
        name: offer("info@brandt.example"),
      }),
    );

    expect((await screen.findByRole("alert")).textContent).toBeTruthy();
    expect(
      screen.getByRole("button", { name: offer("info@brandt.example") }),
    ).toBeTruthy();
  });
});
