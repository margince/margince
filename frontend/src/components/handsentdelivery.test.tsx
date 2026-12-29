// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../i18n/en";
import { SCHEDULED_SENDS_KEY } from "../lib/activitykeys";
import { OpenSourceProvider } from "../lib/opensource";
import { HandSentDelivery } from "./handsentdelivery";

const delivered: components["schemas"]["EmailDelivery"] = {
  state: "parked",
  reason_code: "sent_by_hand",
  sent_by_hand_activity_id: "captured",
  sent_by_hand_provider: "gmail",
  sent_by_hand_at: "2026-06-04T08:00:00Z",
  can_retry_delivery: true,
};
function mount(
  delivery = delivered,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  const open = vi.fn();
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <OpenSourceProvider openSource={open}>
          <HandSentDelivery activityId="original" delivery={delivery} />
        </OpenSourceProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return open;
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("names the captured provider and opens that copy", async () => {
  const open = mount();
  expect(screen.getByText(/Sent by hand from Gmail at/)).toBeTruthy();
  await userEvent.setup().click(
    screen.getByRole("button", {
      name: englishCopy["email.openHandSentCopy"],
    }),
  );
  expect(open).toHaveBeenCalledWith("captured");
});
it("retries the stopped original only when its author chooses to", async () => {
  const requests: Request[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      requests.push(request);
      return new Response(null, { status: 204 });
    }),
  );
  mount();
  expect(requests).toHaveLength(0);
  await userEvent
    .setup()
    .click(
      screen.getByRole("button", { name: englishCopy["email.sendItAnyway"] }),
    );
  await waitFor(() => expect(requests).toHaveLength(1));
  expect(requests[0]?.method).toBe("POST");
  expect(new URL(requests[0]?.url ?? "").pathname).toBe(
    "/v1/activities/original/retry-hand-sent-delivery",
  );
});
it("reads the scheduled queue again once the original goes out after all", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response(null, { status: 204 })),
  );
  const client = new QueryClient();
  const reads = [
    [...SCHEDULED_SENDS_KEY],
    [...SCHEDULED_SENDS_KEY, "history"],
    [...SCHEDULED_SENDS_KEY, "of-activity", "original"],
  ];
  for (const key of reads) client.setQueryData(key, []);
  mount(delivered, client);
  await userEvent
    .setup()
    .click(
      screen.getByRole("button", { name: englishCopy["email.sendItAnyway"] }),
    );
  await waitFor(() =>
    expect(
      reads.map((key) => client.getQueryState(key)?.isInvalidated),
    ).toEqual([true, true, true]),
  );
});
it("offers no captured-copy link or retry when the server withholds them", () => {
  mount({
    state: "parked",
    reason_code: "sent_by_hand",
    can_retry_delivery: false,
  });
  expect(
    screen.getByText(englishCopy["deliveryReason.sentByHand"]),
  ).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});
