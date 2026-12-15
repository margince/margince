// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { resizableWindow } from "../../testing/phonerow.testkit";
import { ContactsScreen } from "./contacts";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown) {
  return new Response(JSON.stringify(body), {
    headers: { "Content-Type": "application/json" },
  });
}

// The import posts by path; the list and the session are read by Request.
function stubApi() {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request | string) => {
      if (typeof request === "string") {
        return jsonResponse({
          results: [
            { index: 0, full_name: "Ada Lovelace", outcome: "created" },
          ],
          staged_for_review: 0,
        });
      }
      if (new URL(request.url).pathname.endsWith("/me")) {
        return jsonResponse(
          meFixture({ allow: { contact: ["read", "create", "update"] } }),
        );
      }
      return jsonResponse({
        data: [],
        page: { next_cursor: null, has_more: false },
      });
    }),
  );
}

describe("the contact list's import drawer", () => {
  it("keeps its report when the window narrows past the head verbs", async () => {
    const width = resizableWindow(1200);
    stubApi();
    window.location.hash = "#/contacts/import";
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <ContactsScreen importing />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const field = await screen.findByTestId("vcard-import-file");
    const input = field.querySelector("input[type=file]");
    if (!(input instanceof HTMLInputElement)) {
      throw new Error("the drawer rendered no file input");
    }
    await userEvent.setup().upload(
      input,
      new File(["BEGIN:VCARD\nFN:Ada Lovelace\nEND:VCARD"], "cards.vcf", {
        type: "text/vcard",
      }),
    );
    const report = await screen.findByTestId("vcard-import-report");

    act(() => width.resize(1000));

    expect(screen.getByTestId("vcard-import-report")).toBe(report);
  });
});
