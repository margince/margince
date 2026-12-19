/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import { DailyHead } from "./daily";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function header(
  coverage: "pending" | "unavailable" | "complete",
  as_of?: string,
) {
  return (
    <DailyHead
      page="front"
      firstName={null}
      dials={null}
      data={homeDeals([], [], { review: { coverage, as_of, decisions: [] } })}
    />
  );
}
it("requests one review and reopens the button when the new edition arrives", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "POST /home/review/refresh": () => new Response(null, { status: 202 }),
  });
  const view = render(header("pending"));
  const request = () =>
    screen.getByRole("button", { name: en["home.refresh.request"] });
  await user.click(request());
  const queued = await screen.findByRole("button", {
    name: en["home.refresh.queued"],
  });
  expect(queued.hasAttribute("disabled")).toBe(true);
  expect(calls.filter((c) => c.path === "/home/review/refresh")).toHaveLength(
    1,
  );
  view.rerender(header("complete", "2026-12-18T07:30:00Z"));
  expect(request().hasAttribute("disabled")).toBe(false);
  view.rerender(header("unavailable"));
  expect(screen.queryByText(en["home.refresh.request"])).toBeNull();
});
it("keeps the last preparation time on a refused request", async () => {
  const user = userEvent.setup();
  stubApi({
    "POST /home/review/refresh": () =>
      jsonResponse({ status: 409, title: "Conflict" }, 409),
  });
  render(header("complete", "2026-12-18T07:30:00Z"));
  await user.click(
    screen.getByRole("button", { name: en["home.refresh.request"] }),
  );
  expect((await screen.findByRole("alert")).textContent).toContain(
    en["home.refresh.limit"],
  );
  expect(screen.getByText(/Prepared at/)).toBeTruthy();
});

it.each([
  {
    daily: true,
    retryAt: "2026-12-19T17:00:00Z",
    message: en["home.refresh.tomorrow"],
  },
  {
    daily: false,
    retryAt: "2026-12-19T10:33:30Z",
    message: "Refresh in 2 min",
  },
])(
  "shows the server's actual refresh limit in place of the button (daily=$daily)",
  async ({ daily, retryAt, message }) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      vi.setSystemTime(new Date("2026-12-19T10:32:00Z"));
      const user = userEvent.setup();
      stubApi({
        "POST /home/review/refresh": () =>
          jsonResponse(
            {
              status: 409,
              code: "conflict",
              details: { daily_limit: daily, retry_at: retryAt },
            },
            409,
          ),
      });
      render(header("complete", "2026-12-19T09:01:00Z"));
      await user.click(
        screen.getByRole("button", { name: en["home.refresh.request"] }),
      );
      expect(await screen.findByText(message)).toBeTruthy();
      expect(screen.queryByRole("alert")).toBeNull();
      expect(
        screen.queryByRole("button", { name: en["home.refresh.request"] }),
      ).toBeNull();
      expect(screen.getByText(/Prepared at/)).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  },
);
