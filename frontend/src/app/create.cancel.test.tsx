/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CompaniesScreen } from "../features/companies/companies";
import { ContactsScreen } from "../features/contacts/contacts";
import { DealsScreen } from "../features/deals/deals";
import { LeadsScreen } from "../features/leads/leads";
import { LocaleProvider } from "../i18n";
import { seedWriter } from "../testing/mefixture";

// The create forms the list screens really open, with the fields, required marks
// and defaults they ship. A form that fails its untouched Cancel is found here,
// not in a copy of it.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const emptyPage = { data: [], page: { next_cursor: null, has_more: false } };

const pipeline = {
  id: "pl",
  name: "Sales",
  is_default: true,
  position: 0,
  stages: [
    {
      id: "s1",
      pipeline_id: "pl",
      name: "Qualify",
      position: 1,
      semantic: "open",
      win_probability: 20,
    },
  ],
};

function stubApi() {
  const writes: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const method = request?.method ?? init?.method ?? "GET";
      const path = new URL(
        request ? request.url : String(input),
        "https://test.local",
      ).pathname;
      // A report is read with a POST body, so it is no write.
      if (method !== "GET" && !path.startsWith("/v1/reports/")) {
        writes.push(`${method} ${path}`);
      }
      const page = path.endsWith("/pipelines")
        ? { ...emptyPage, data: [pipeline] }
        : emptyPage;
      return new Response(JSON.stringify(page), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return writes;
}

const screens: ReadonlyArray<readonly [string, ReactNode]> = [
  ["lead", <LeadsScreen key="lead" />],
  ["contact", <ContactsScreen key="contact" />],
  ["company", <CompaniesScreen key="company" />],
  ["deal", <DealsScreen key="deal" />],
];

const ways = {
  "a pointer press": async (user: ReturnType<typeof userEvent.setup>) => {
    const cancel = screen.getByRole("button", { name: "Cancel" });
    await user.pointer([{ keys: "[MouseLeft>]", target: cancel }]);
    await user.pointer([{ keys: "[/MouseLeft]", target: cancel }]);
  },
  Enter: async (user: ReturnType<typeof userEvent.setup>) => {
    screen.getByRole("button", { name: "Cancel" }).focus();
    await user.keyboard("{Enter}");
  },
  Space: async (user: ReturnType<typeof userEvent.setup>) => {
    screen.getByRole("button", { name: "Cancel" }).focus();
    await user.keyboard(" ");
  },
  Escape: (user: ReturnType<typeof userEvent.setup>) =>
    user.keyboard("{Escape}"),
};

describe.each(screens)("the %s create form, untouched", (_name, ui) => {
  it.each(Object.entries(ways))(
    "closes on the first %s, with no error and no write, and focus returns to the opener",
    async (_way, act) => {
      const writes = stubApi();
      const user = userEvent.setup();
      render(
        <QueryClientProvider client={seedWriter(new QueryClient())}>
          <LocaleProvider initial="en">{ui}</LocaleProvider>
        </QueryClientProvider>,
      );
      const opener = await screen.findByTestId("new-record");
      await user.click(opener);
      await screen.findByRole("dialog");
      await act(user);
      expect(screen.queryByText(/is required/)).toBeNull();
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      expect(writes).toEqual([]);
      await waitFor(() => expect(opener).toHaveFocus());
    },
  );
});
