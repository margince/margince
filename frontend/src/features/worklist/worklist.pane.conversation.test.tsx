/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import {
  ACTIVITY,
  presentation,
} from "../../testing/emailpresentation.fixtures";
import { ConversationPanel } from "./worklist.pane.conversation";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// What a reader may see is the server's answer to each read, not to the first.
it("waits for its own answer beside another panel that has one", async () => {
  let asked = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn((input: RequestInfo | URL) => {
      const url = input instanceof Request ? input.url : String(input);
      if (!url.includes("email-presentation")) {
        return Promise.resolve(new Response("{}", { status: 404 }));
      }
      asked += 1;
      return asked === 1
        ? Promise.resolve(
            new Response(JSON.stringify(presentation()), {
              status: 200,
              headers: { "Content-Type": "application/json" },
            }),
          )
        : new Promise<Response>(() => undefined);
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const both = (second: boolean) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ConversationPanel activityId={ACTIVITY} />
        <section aria-label="second">
          {second && <ConversationPanel activityId={ACTIVITY} />}
        </section>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(both(false));
  expect(await screen.findByText("Attached, as agreed.")).toBeTruthy();

  rerender(both(true));
  const second = within(screen.getByRole("region", { name: "second" }));
  expect(second.queryByText("Attached, as agreed.")).toBeNull();
  expect(asked).toBe(2);
});
